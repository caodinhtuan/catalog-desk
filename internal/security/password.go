package security

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const iterations = 600000

// Argon2id uses the OWASP minimum profile: 19 MiB, two passes, one lane.
const argonMemory uint32 = 19 * 1024
const argonTime uint32 = 2
const argonThreads uint8 = 1

func HashPassword(password string) (string, error) {
	if len(password) > 1024 {
		return "", fmt.Errorf("password exceeds 1024 bytes")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, 32)
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory,
		argonTime,
		argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

func CheckPassword(encoded, password string) bool {
	if len(password) > 1024 || len(encoded) > 256 {
		return false
	}
	if strings.HasPrefix(encoded, "pbkdf2-sha256$") {
		return checkLegacyPassword(encoded, password)
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false
	}
	var memory, passes uint32
	var lanes uint8
	if n, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &passes, &lanes); err != nil || n != 3 {
		return false
	}
	// Bound work before allocating memory; accept only canonical parameter encoding.
	if memory < argonMemory || memory > 64*1024 || passes < 2 || passes > 4 || lanes < 1 || lanes > 4 || parts[3] != fmt.Sprintf(
		"m=%d,t=%d,p=%d",
		memory,
		passes,
		lanes,
	) {
		return false
	}
	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil || len(salt) != 16 {
		return false
	}
	want, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil || len(want) != 32 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, passes, memory, lanes, 32)
	return subtle.ConstantTimeCompare(got, want) == 1
}

// Existing accounts remain usable; creating/changing a password writes Argon2id.
func checkLegacyPassword(encoded, password string) bool {

	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" || len(password) > 1024 {
		return false
	}
	n, err := strconv.Atoi(parts[1])
	if err != nil || n < iterations || n > 2000000 {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil || len(salt) != 16 {
		return false
	}
	want, err := hex.DecodeString(parts[3])
	if err != nil || len(want) != 32 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, n, 32)
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

func Digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
