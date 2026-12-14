package service

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/data"
	"github.com/helalha7/whatsapp-middleware/internal/httpx"
	"github.com/helalha7/whatsapp-middleware/internal/token"
)

type serviceUpdateInput struct {
	Name            *string         `json:"name"`
	Description     json.RawMessage `json:"description"`
	DurationMinutes *int            `json:"duration_minutes"`
	Price           *string         `json:"price"`
	IsActive        *bool           `json:"is_active"`
	Version         int             `json:"version"`
}

func (input serviceUpdateInput) empty() bool {
	return input.Name == nil && input.Description == nil && input.DurationMinutes == nil && input.Price == nil && input.IsActive == nil
}

func (input serviceUpdateInput) applyTo(service *Service, description *string) {
	if input.Name != nil {
		service.Name = *input.Name
	}
	if input.Description != nil {
		service.Description = description
	}
	if input.DurationMinutes != nil {
		service.DurationMinutes = *input.DurationMinutes
	}
	if input.Price != nil {
		service.Price = *input.Price
	}
	if input.IsActive != nil {
		service.IsActive = *input.IsActive
	}
}

type hoursInput struct {
	DayOfWeek *time.Weekday `json:"day_of_week"`
	OpensAt   string        `json:"opens_at"`
	ClosesAt  string        `json:"closes_at"`
}

func readTenantID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	identity, _ := token.IdentityFromContext(r.Context())
	if identity.TenantID == nil {
		httpx.ResourceNotFoundResponse(w, r)
		return 0, false
	}
	return int64(*identity.TenantID), true
}

func readServiceScope(w http.ResponseWriter, r *http.Request) (int64, int64, bool) {
	tenantID, ok := readTenantID(w, r)
	if !ok {
		return 0, 0, false
	}
	serviceID, err := httpx.ReadInt64IDParam(r, "serviceId")
	if err != nil {
		httpx.ResourceNotFoundResponse(w, r)
		return 0, 0, false
	}
	return tenantID, serviceID, true
}

func parseIntervals(input []hoursInput) ([]Hours, error) {
	if input == nil {
		return nil, errors.New("provide an array of intervals; use [] to clear custom hours")
	}
	intervals := make([]Hours, 0, len(input))
	for i, entry := range input {
		if entry.DayOfWeek == nil {
			return nil, fmt.Errorf("interval %d: day_of_week must be provided", i+1)
		}
		hours := Hours{
			DayOfWeek: *entry.DayOfWeek,
			OpensAt:   withSeconds(entry.OpensAt),
			ClosesAt:  withSeconds(entry.ClosesAt),
		}
		if err := hours.Validate(); err != nil {
			return nil, fmt.Errorf("interval %d: %w", i+1, err)
		}
		intervals = append(intervals, hours)
	}

	slices.SortFunc(intervals, func(a, b Hours) int {
		if day := cmp.Compare(a.DayOfWeek, b.DayOfWeek); day != 0 {
			return day
		}
		return cmp.Compare(a.OpensAt, b.OpensAt)
	})
	for i := 1; i < len(intervals); i++ {
		previous, current := intervals[i-1], intervals[i]
		if current.DayOfWeek == previous.DayOfWeek && current.OpensAt < previous.ClosesAt {
			return nil, fmt.Errorf("%s intervals %s–%s and %s–%s overlap",
				current.DayOfWeek, previous.OpensAt, previous.ClosesAt, current.OpensAt, current.ClosesAt)
		}
	}
	return intervals, nil
}

func withSeconds(value string) string {
	if len(value) == len("15:04") {
		return value + ":00"
	}
	return value
}

func validateVersion(w http.ResponseWriter, r *http.Request, version int) bool {
	if version > 0 {
		return true
	}
	httpx.ValidationFailedResponse(w, r, map[string]string{"version": "must be greater than zero"})
	return false
}

func validateServiceInput(w http.ResponseWriter, r *http.Request, service *Service) bool {
	service.Name = strings.TrimSpace(service.Name)
	if err := service.Validate(); err != nil {
		httpx.ValidationFailedResponse(w, r, map[string]string{"service": err.Error()})
		return false
	}
	whole, fraction, _ := strings.Cut(service.Price, ".")
	whole = strings.TrimLeft(whole, "0")
	if whole == "" {
		whole = "0"
	}
	service.Price = whole + "." + fraction + strings.Repeat("0", 2-len(fraction))
	return true
}

func writeStoreError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, data.ErrRecordNotFound):
		httpx.ResourceNotFoundResponse(w, r)
	case errors.Is(err, data.ErrEditConflict):
		httpx.ErrorResponse(w, r, http.StatusConflict, "the service has changed; reload it before editing")
	case errors.Is(err, data.ErrDuplicateRecord):
		httpx.DuplicateRecordResponse(w, r)
	default:
		httpx.ServerErrorResponse(w, r, err)
	}
}
