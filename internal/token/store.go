package token

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/data"
)

const expiryLayout = "2006-01-02 15:04:05.000000"

type Store struct {
	DB *sql.DB
}

// Insert binds the token to the same credentials the caller verified.
func (s *Store) Insert(ctx context.Context, token Token, verifiedPasswordHash string) error {
	query := `
		INSERT INTO tokens (token_hash, username, expires_at)
		SELECT ?, username, ?
		FROM accounts
		WHERE username = ? AND password_hash = ?
	`
	result, err := s.DB.ExecContext(
		ctx, query, token.Hash[:], token.ExpiresAt.UTC().Format(expiryLayout), token.Username, verifiedPasswordHash,
	)
	if err != nil {
		if data.IsDuplicateError(err) {
			return data.ErrDuplicateRecord
		}
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return data.ErrRecordNotFound
	}
	return nil
}

// Get looks up an unexpired token.
func (s *Store) Get(ctx context.Context, hash [sha256.Size]byte) (*Token, error) {
	query := `
		SELECT username, DATE_FORMAT(expires_at, '%Y-%m-%d %H:%i:%s.%f')
		FROM tokens
		WHERE token_hash = ? AND expires_at > UTC_TIMESTAMP(6)
	`
	token := Token{Hash: hash}
	var expiresAt string
	err := s.DB.QueryRowContext(ctx, query, hash[:]).Scan(&token.Username, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, data.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}

	token.ExpiresAt, err = time.Parse(expiryLayout, expiresAt)
	if err != nil {
		return nil, err
	}
	return &token, nil
}

// GetIdentity resolves the current account for an unexpired token.
func (s *Store) GetIdentity(ctx context.Context, hash [sha256.Size]byte) (*Identity, error) {
	query := `
		SELECT accounts.username, accounts.role, accounts.tenant_id
		FROM tokens
		JOIN accounts ON accounts.username = tokens.username
		WHERE tokens.token_hash = ? AND tokens.expires_at > UTC_TIMESTAMP(6)
	`
	var identity Identity
	err := s.DB.QueryRowContext(ctx, query, hash[:]).Scan(
		&identity.Username, &identity.Role, &identity.TenantID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, data.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	return &identity, nil
}

func (s *Store) Delete(ctx context.Context, hash [sha256.Size]byte) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM tokens WHERE token_hash = ?`, hash[:])
	return err
}
