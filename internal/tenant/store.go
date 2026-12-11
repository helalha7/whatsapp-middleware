package tenant

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/helalha7/whatsapp-middleware/internal/account"
	"github.com/helalha7/whatsapp-middleware/internal/data"
)

const tenantColumns = `id, created_at, version, name, waba_id, phone_number_id, display_phone_number`

type Store struct {
	DB *sql.DB
}

// Insert creates the tenant and its owner account together.
func (s *Store) Insert(
	ctx context.Context,
	tenant *Tenant,
	owner account.Account,
) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	query := `
		INSERT INTO tenants (
			name, waba_id, phone_number_id, display_phone_number, access_token
		)
		VALUES (?, ?, ?, ?, ?)
	`
	args := []any{
		tenant.Name,
		tenant.WABAID,
		tenant.PhoneNumberID,
		tenant.DisplayPhoneNumber,
		tenant.AccessToken,
	}

	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		if data.IsDuplicateError(err) {
			return data.ErrDuplicateRecord
		}
		return err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return err
	}

	query = `
		SELECT id, created_at, version
		FROM tenants
		WHERE id = ?
	`
	inserted := *tenant
	err = tx.QueryRowContext(ctx, query, id).Scan(
		&inserted.ID,
		&inserted.CreatedAt,
		&inserted.Version,
	)
	if err != nil {
		return fmt.Errorf("read generated fields for inserted tenant %d: %w", id, err)
	}

	owner.Role = account.RoleTenantOwner
	owner.TenantID = &inserted.ID
	accounts := &account.Store{DB: tx}
	if err := accounts.Insert(ctx, &owner); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	*tenant = inserted
	return nil
}

func (s *Store) Get(
	ctx context.Context,
	id int,
) (*Tenant, error) {
	query := `
		SELECT ` + tenantColumns + `
		FROM tenants
		WHERE id = ?
	`
	return scanTenant(s.DB.QueryRowContext(ctx, query, id))
}

// GetAll returns a page of tenants using filters the caller has already validated.
func (s *Store) GetAll(
	ctx context.Context,
	filters data.Filters,
) ([]Tenant, data.Metadata, error) {
	var totalRecords int
	query := `SELECT COUNT(*) FROM tenants`
	if err := s.DB.QueryRowContext(ctx, query).Scan(&totalRecords); err != nil {
		return nil, data.Metadata{}, err
	}

	metadata := data.CalculateMetadata(totalRecords, filters.Page, filters.PageSize)
	tenants := make([]Tenant, 0)
	if filters.Page > metadata.LastPage {
		return tenants, metadata, nil
	}

	sortColumn := "`" + strings.ReplaceAll(filters.SortColumn(), "`", "``") + "`"
	query = fmt.Sprintf(`
		SELECT %s
		FROM tenants
		ORDER BY %s %s, id
		LIMIT ? OFFSET ?
	`, tenantColumns, sortColumn, filters.SortDirection())
	rows, err := s.DB.QueryContext(ctx, query, filters.Limit(), filters.Offset())
	if err != nil {
		return nil, data.Metadata{}, err
	}
	defer rows.Close()

	for rows.Next() {
		tenant, err := scanTenant(rows)
		if err != nil {
			return nil, data.Metadata{}, err
		}
		tenants = append(tenants, *tenant)
	}
	if err := rows.Err(); err != nil {
		return nil, data.Metadata{}, err
	}

	return tenants, metadata, nil
}

// Update saves the tenant if its version still matches. An empty access
// token preserves the saved value.
func (s *Store) Update(
	ctx context.Context,
	tenant *Tenant,
) error {
	query := `
		UPDATE tenants
		SET name = ?,
			waba_id = ?,
			phone_number_id = ?,
			display_phone_number = ?,
			access_token = COALESCE(NULLIF(?, ''), access_token),
			version = version + 1
		WHERE id = ? AND version = ?
	`
	args := []any{
		tenant.Name,
		tenant.WABAID,
		tenant.PhoneNumberID,
		tenant.DisplayPhoneNumber,
		tenant.AccessToken,
		tenant.ID,
		tenant.Version,
	}

	result, err := s.DB.ExecContext(ctx, query, args...)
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
		return data.ErrEditConflict
	}

	tenant.Version++
	return nil
}

func (s *Store) Delete(
	ctx context.Context,
	id int,
) error {
	query := `DELETE FROM tenants WHERE id = ?`
	result, err := s.DB.ExecContext(ctx, query, id)
	if err != nil {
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

func (s *Store) GetMessagingCredentials(
	ctx context.Context,
	wabaID string,
) (int64, string, error) {
	query := `
		SELECT id, access_token
		FROM tenants
		WHERE waba_id = ?
	`
	var tenantID int64
	var accessToken string
	err := s.DB.QueryRowContext(ctx, query, wabaID).Scan(
		&tenantID,
		&accessToken,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", data.ErrRecordNotFound
	}
	if err != nil {
		return 0, "", err
	}

	return tenantID, accessToken, nil
}

type tenantScanner interface {
	Scan(dest ...any) error
}

func scanTenant(row tenantScanner) (*Tenant, error) {
	var tenant Tenant
	err := row.Scan(
		&tenant.ID,
		&tenant.CreatedAt,
		&tenant.Version,
		&tenant.Name,
		&tenant.WABAID,
		&tenant.PhoneNumberID,
		&tenant.DisplayPhoneNumber,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, data.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}

	return &tenant, nil
}
