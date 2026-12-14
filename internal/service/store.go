package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/data"
)

type Store struct {
	DB *sql.DB
}

func (s *Store) Insert(ctx context.Context, service *Service) error {
	if err := service.Validate(); err != nil {
		return err
	}

	query := `
		INSERT INTO services (tenant_id, name, description, duration_minutes, price)
		VALUES (?, ?, ?, ?, ?)
	`
	result, err := s.DB.ExecContext(
		ctx, query, service.TenantID, service.Name, service.Description,
		service.DurationMinutes, service.Price,
	)
	if data.IsForeignKeyViolation(err) {
		return data.ErrRecordNotFound
	}
	if err != nil {
		return err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	service.ID = id
	service.IsActive = true
	service.Version = 1
	return nil
}

func (s *Store) Get(ctx context.Context, tenantID, serviceID int64) (*Service, error) {
	query := `
		SELECT id, tenant_id, name, description, duration_minutes, price, is_active, version
		FROM services
		WHERE tenant_id = ? AND id = ?
	`
	return scanService(s.DB.QueryRowContext(ctx, query, tenantID, serviceID))
}

func (s *Store) ListByTenant(ctx context.Context, tenantID int64, activeOnly bool) ([]Service, error) {
	query := `
		SELECT id, tenant_id, name, description, duration_minutes, price, is_active, version
		FROM services
		WHERE tenant_id = ?
	`
	if activeOnly {
		query += " AND is_active = TRUE"
	}
	query += " ORDER BY id"
	rows, err := s.DB.QueryContext(ctx, query, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	services := make([]Service, 0)
	for rows.Next() {
		service, err := scanService(rows)
		if err != nil {
			return nil, err
		}
		services = append(services, *service)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return services, nil
}

// Update saves the details if the service version still matches. Setting
// IsActive to false retires the service without removing its hours.
func (s *Store) Update(ctx context.Context, service *Service) error {
	if err := service.Validate(); err != nil {
		return err
	}

	query := `
		UPDATE services
		SET name = ?, description = ?, duration_minutes = ?, price = ?, is_active = ?,
		    version = version + 1
		WHERE tenant_id = ? AND id = ? AND version = ?
	`
	result, err := s.DB.ExecContext(
		ctx, query, service.Name, service.Description, service.DurationMinutes,
		service.Price, service.IsActive, service.TenantID, service.ID, service.Version,
	)
	if err != nil {
		return err
	}
	if err := checkServiceUpdate(ctx, s.DB, result, service.TenantID, service.ID); err != nil {
		return err
	}
	service.Version++
	return nil
}

// GetSchedule reads the hours and their version together, including when the
// service has no custom hours.
func (s *Store) GetSchedule(ctx context.Context, tenantID, serviceID int64) (*Schedule, error) {
	query := `
		SELECT s.version, h.day_of_week, h.opens_at, h.closes_at
		FROM services AS s
		LEFT JOIN service_hours AS h ON h.service_id = s.id
		WHERE s.tenant_id = ? AND s.id = ?
		ORDER BY h.day_of_week, h.opens_at
	`
	rows, err := s.DB.QueryContext(ctx, query, tenantID, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	schedule := Schedule{Intervals: make([]Hours, 0)}
	for rows.Next() {
		var day sql.NullInt64
		var opensAt, closesAt sql.NullString
		if err := rows.Scan(&schedule.Version, &day, &opensAt, &closesAt); err != nil {
			return nil, err
		}
		if day.Valid {
			schedule.Intervals = append(schedule.Intervals, Hours{
				DayOfWeek: time.Weekday(day.Int64),
				OpensAt:   opensAt.String,
				ClosesAt:  closesAt.String,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if schedule.Version == 0 {
		return nil, data.ErrRecordNotFound
	}
	return &schedule, nil
}

// ReplaceSchedule replaces all custom hours in one transaction and advances
// the parent version. An empty schedule restores inheritance.
func (s *Store) ReplaceSchedule(ctx context.Context, tenantID, serviceID int64, schedule *Schedule) error {
	for i, hours := range schedule.Intervals {
		if err := hours.Validate(); err != nil {
			return fmt.Errorf("service hours interval %d: %w", i+1, err)
		}
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE services SET version = version + 1
		WHERE tenant_id = ? AND id = ? AND version = ?
	`, tenantID, serviceID, schedule.Version)
	if err != nil {
		return err
	}
	if err := checkServiceUpdate(ctx, tx, result, tenantID, serviceID); err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
		DELETE h FROM service_hours AS h
		JOIN services AS s ON s.id = h.service_id
		WHERE s.tenant_id = ? AND s.id = ?
	`, tenantID, serviceID)
	if err != nil {
		return err
	}

	query := `
		INSERT INTO service_hours (service_id, day_of_week, opens_at, closes_at)
		SELECT id, ?, ?, ? FROM services WHERE tenant_id = ? AND id = ?
	`
	for _, hours := range schedule.Intervals {
		_, err := tx.ExecContext(ctx, query, hours.DayOfWeek, hours.OpensAt, hours.ClosesAt, tenantID, serviceID)
		if data.IsDuplicateError(err) {
			return data.ErrDuplicateRecord
		}
		if err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	schedule.Version++
	return nil
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func checkServiceUpdate(ctx context.Context, db rowQuerier, result sql.Result, tenantID, serviceID int64) error {
	affected, err := result.RowsAffected()
	if err != nil || affected > 0 {
		return err
	}

	var id int64
	err = db.QueryRowContext(ctx, `SELECT id FROM services WHERE tenant_id = ? AND id = ?`, tenantID, serviceID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return data.ErrRecordNotFound
	}
	if err != nil {
		return err
	}
	return data.ErrEditConflict
}

type scanner interface {
	Scan(dest ...any) error
}

func scanService(row scanner) (*Service, error) {
	var service Service
	err := row.Scan(
		&service.ID, &service.TenantID, &service.Name, &service.Description,
		&service.DurationMinutes, &service.Price, &service.IsActive, &service.Version,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, data.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	return &service, nil
}
