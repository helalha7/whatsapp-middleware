package business

import (
	"context"
	"database/sql"
	"errors"

	"github.com/helalha7/whatsapp-middleware/internal/data"
)

type Store struct {
	DB *sql.DB
}

func (s *Store) Get(ctx context.Context, tenantID int64) (*Profile, error) {
	query := `
		SELECT name, description, address, timezone, walk_in_policy, latitude, longitude
		FROM business_information
		WHERE tenant_id = ?
	`
	profile := Profile{TenantID: tenantID}
	err := s.DB.QueryRowContext(ctx, query, tenantID).Scan(
		&profile.Name,
		&profile.Description,
		&profile.Address,
		&profile.Timezone,
		&profile.WalkInPolicy,
		&profile.Latitude,
		&profile.Longitude,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, data.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	return &profile, nil
}

// Save creates or replaces the profile and reports whether it was created.
func (s *Store) Save(ctx context.Context, profile Profile) (*Profile, bool, error) {
	query := `
		INSERT INTO business_information (
			name, description, address, timezone, walk_in_policy, latitude, longitude, tenant_id
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`
	args := []any{
		profile.Name,
		profile.Description,
		profile.Address,
		profile.Timezone,
		profile.WalkInPolicy,
		profile.Latitude,
		profile.Longitude,
		profile.TenantID,
	}

	_, err := s.DB.ExecContext(ctx, query, args...)
	created := err == nil
	switch {
	case data.IsForeignKeyViolation(err):
		return nil, false, data.ErrRecordNotFound
	case data.IsDuplicateError(err):
		query = `
			UPDATE business_information
			SET name = ?, description = ?, address = ?, timezone = ?,
				walk_in_policy = ?, latitude = ?, longitude = ?
			WHERE tenant_id = ?
		`
		_, err = s.DB.ExecContext(ctx, query, args...)
	}
	if err != nil {
		return nil, false, err
	}

	saved, err := s.Get(ctx, profile.TenantID)
	return saved, created, err
}
