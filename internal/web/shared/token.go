package shared

import (
	"crypto/rand"
	"encoding/hex"
)

func Token() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

type CSRFKey struct{}
