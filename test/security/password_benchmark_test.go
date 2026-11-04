package security_test

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"testing"

	"catalog-desk/internal/security"

	"golang.org/x/crypto/argon2"
)

var _ []byte

// Same password/salt/key length; includes KDF work, excludes database and HTTP.
func BenchmarkPasswordKDF(b *testing.B) {
	password := "Benchmark-password-2026!"
	salt := []byte("0123456789abcdef")
	b.Run(
		"PBKDF2_SHA256_600000", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				var err error
				_, err = pbkdf2.Key(sha256.New, password, salt, 600000, 32)
				if err != nil {
					b.Fatal(err)
				}
			}
		},
	)
	for _, p := range []struct {
		name           string
		memory, passes uint32
		lanes          uint8
	}{
		{"Argon2id_19MiB_t2_p1", 19 * 1024, 2, 1},
		{"Argon2id_32MiB_t2_p1", 32 * 1024, 2, 1},
		{"Argon2id_64MiB_t3_p1", 64 * 1024, 3, 1},
	} {
		b.Run(
			p.name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					_ = argon2.IDKey([]byte(password), salt, p.passes, p.memory, p.lanes, 32)
				}
			},
		)
	}
}

func BenchmarkPasswordVerify(b *testing.B) {
	encoded, err := security.HashPassword("Benchmark-password-2026!")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if !security.CheckPassword(encoded, "Benchmark-password-2026!") {
			b.Fatal("verification failed")
		}
	}
}
