package account

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	minPasswordCharacters  = 8
	bcryptMaxPasswordBytes = 72
	bcryptCost             = 12
)

var ErrPasswordTooShort = fmt.Errorf("password must be at least %d characters long", minPasswordCharacters)

type Role string

const (
	RolePlatformAdmin Role = "platform_admin"
	RoleTenantOwner   Role = "tenant_owner"
)

type Account struct {
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	Role         Role   `json:"role"`
	TenantID     *int   `json:"tenant_id,omitempty"`
}

func (a *Account) ValidateUsername() error {
	username := a.Username
	switch {
	case strings.TrimSpace(username) == "":
		return errors.New("must be provided")
	case utf8.RuneCountInString(username) < 5:
		return errors.New("must be at least 5 characters long")
	case utf8.RuneCountInString(username) > 64:
		return errors.New("must not be more than 64 characters long")
	case strings.ContainsFunc(username, func(r rune) bool { return r < ' ' || r > '~' }):
		return errors.New("must contain only printable ASCII characters")
	default:
		return nil
	}
}

func (a *Account) SetPassword(password string) error {
	if len(password) > bcryptMaxPasswordBytes {
		return bcrypt.ErrPasswordTooLong
	}
	if utf8.RuneCountInString(password) < minPasswordCharacters {
		return ErrPasswordTooShort
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return err
	}
	a.PasswordHash = string(hash)
	return nil
}

// PasswordMatches returns false for a mismatch and an error for an invalid stored hash.
func (a *Account) PasswordMatches(password string) (bool, error) {
	if len(password) > bcryptMaxPasswordBytes {
		return false, nil
	}

	err := bcrypt.CompareHashAndPassword([]byte(a.PasswordHash), []byte(password))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return false, nil
	}

	return err == nil, err
}
