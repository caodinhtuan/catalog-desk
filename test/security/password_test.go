package security_test

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"catalog-desk/internal/model"
	"catalog-desk/internal/security"
)

func TestPasswordsAndPermissionDefaults(t *testing.T) {
	hash, err := security.HashPassword("Correct Horse Battery Staple")
	if err != nil {
		t.Fatal(err)
	}
	if !security.CheckPassword(hash, "Correct Horse Battery Staple") || security.CheckPassword(hash, "wrong") {
		t.Fatal("password verification failed")
	}
	for _, value := range []string{"plaintext", "pbkdf2-sha256$1$aa$bb", "pbkdf2-sha256$9999999999$aa$bb"} {
		if security.CheckPassword(value, "anything") {
			t.Fatal("invalid hash accepted")
		}
	}
	if (&model.User{Role: "admin", Active: false}).Can("admin") || (&model.User{
		Role:   "unexpected",
		Active: true,
	}).Can("read") || (&model.User{Role: "admin", Active: true}).Can("unknown") {
		t.Fatal("access must default to deny")
	}
}

func TestArgon2idEncodingAndLegacyCompatibility(t *testing.T) {
	const password = "Correct Horse Battery Staple"
	first, err := security.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	second, err := security.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first, "$argon2id$v=19$m=19456,t=2,p=1$") || first == second {
		t.Fatal("expected Argon2id with independent salts")
	}
	salt := []byte("0123456789abcdef")
	key, err := pbkdf2.Key(sha256.New, password, salt, 600000, 32)
	if err != nil {
		t.Fatal(err)
	}
	legacy := fmt.Sprintf("pbkdf2-sha256$600000$%x$%x", salt, key)
	if !security.CheckPassword(legacy, password) || security.CheckPassword(legacy, "wrong") {
		t.Fatal("legacy compatibility failed")
	}
	for _, bad := range []string{
		strings.Replace(first, "m=19456", "m=4294967295", 1),
		strings.Replace(first, "t=2", "t=0", 1),
		strings.Replace(first, "p=1", "p=0", 1),
		strings.Replace(first, "v=19", "v=18", 1),
		first + "$extra",
		strings.Replace(first, "t=2,p=1", "t=2,p=1junk", 1),
	} {
		if security.CheckPassword(bad, password) {
			t.Fatal("malformed hash accepted")
		}
	}
	if security.CheckPassword(first, strings.Repeat("x", 1025)) {
		t.Fatal("oversize password accepted")
	}
	if _, err := security.HashPassword(strings.Repeat("x", 1025)); err == nil {
		t.Fatal("oversize password hashed")
	}
}
