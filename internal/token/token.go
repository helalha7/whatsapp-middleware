package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"
)

const secretSize = 32

type Token struct {
	Username  string            `json:"username"`
	Hash      [sha256.Size]byte `json:"-"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// New returns the bearer token separately from the record that is safe to store.
func New(username string, ttl time.Duration) (string, Token, error) {
	if ttl <= 0 {
		return "", Token{}, errors.New("token lifetime must be positive")
	}

	var secret [secretSize]byte
	rand.Read(secret[:])
	plaintext := base64.RawURLEncoding.EncodeToString(secret[:])

	return plaintext, Token{
		Username:  username,
		Hash:      Hash(plaintext),
		ExpiresAt: time.Now().UTC().Add(ttl).Truncate(time.Microsecond),
	}, nil
}

func Hash(plaintext string) [sha256.Size]byte {
	return sha256.Sum256([]byte(plaintext))
}
