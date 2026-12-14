package service

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var pricePattern = regexp.MustCompile(`^[0-9]{1,8}(\.[0-9]{1,2})?$`)

type Service struct {
	ID              int64   `json:"id"`
	TenantID        int64   `json:"-"`
	Name            string  `json:"name"`
	Description     *string `json:"description"`
	DurationMinutes int     `json:"duration_minutes"`
	Price           string  `json:"price"` // Exact decimal amount in ILS.
	IsActive        bool    `json:"is_active"`
	Version         int     `json:"version"`
}

func (s Service) Validate() error {
	switch {
	case strings.TrimSpace(s.Name) == "" || utf8.RuneCountInString(s.Name) > 120:
		return errors.New("service name must contain 1 to 120 characters")
	case s.Description != nil && utf8.RuneCountInString(*s.Description) > 500:
		return errors.New("service description must not exceed 500 characters")
	case s.DurationMinutes < 1 || s.DurationMinutes > 65535:
		return errors.New("service duration must be between 1 and 65535 minutes")
	case !pricePattern.MatchString(s.Price):
		return errors.New("service price must be an ILS decimal between 0 and 99999999.99 with at most two decimal places")
	}
	return nil
}

type Hours struct {
	DayOfWeek time.Weekday `json:"day_of_week"`
	OpensAt   string       `json:"opens_at"`  // Local wall-clock time, HH:MM:SS.
	ClosesAt  string       `json:"closes_at"` // May be 24:00:00 for the end of the day.
}

func (h Hours) Validate() error {
	switch {
	case h.DayOfWeek < time.Sunday || h.DayOfWeek > time.Saturday:
		return errors.New("day of week must be between 0 and 6")
	case !isClockTime(h.OpensAt):
		return errors.New("opening time must be a local time in HH:MM:SS format")
	case h.ClosesAt != "24:00:00" && !isClockTime(h.ClosesAt):
		return errors.New("closing time must be a local time in HH:MM:SS format")
	case h.OpensAt >= h.ClosesAt:
		return errors.New("opening time must be before closing time")
	}
	return nil
}

func isClockTime(value string) bool {
	const format = "15:04:05"
	parsed, err := time.Parse(format, value)
	return err == nil && parsed.Format(format) == value
}

// Schedule carries the parent service version for optimistic updates.
// An empty Intervals slice means the service inherits the business schedule.
type Schedule struct {
	Version   int     `json:"version"`
	Intervals []Hours `json:"intervals"`
}
