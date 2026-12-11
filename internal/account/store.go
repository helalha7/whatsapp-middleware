package account

import (
	"context"
	"database/sql"
	"errors"

	"github.com/helalha7/whatsapp-middleware/internal/data"
)

type accountDB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type Store struct {
	DB accountDB
}

func (s *Store) Insert(
	ctx context.Context,
	account *Account,
) error {
	query := `
		INSERT INTO accounts (username, password_hash, role, tenant_id)
		VALUES (?, ?, ?, ?)
	`
	_, err := s.DB.ExecContext(ctx, query, account.Username, account.PasswordHash, account.Role, account.TenantID)
	switch {
	case data.IsDuplicateError(err):
		return data.ErrDuplicateRecord
	case data.IsForeignKeyViolation(err):
		return data.ErrRecordNotFound
	default:
		return err
	}
}

func (s *Store) GetByUsername(
	ctx context.Context,
	username string,
) (*Account, error) {
	query := `
		SELECT username, password_hash, role, tenant_id
		FROM accounts
		WHERE username = ?
	`
	var account Account
	err := s.DB.QueryRowContext(ctx, query, username).Scan(
		&account.Username,
		&account.PasswordHash,
		&account.Role,
		&account.TenantID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, data.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	return &account, nil
}
