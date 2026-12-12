package business

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

const DefaultTimezone = "Asia/Jerusalem"

type Profile struct {
	TenantID     int      `json:"-"`
	Name         string   `json:"name"`
	Description  *string  `json:"description"`
	Address      *string  `json:"address"`
	Timezone     string   `json:"timezone"`
	WalkInPolicy *string  `json:"walk_in_policy"`
	Latitude     *float64 `json:"latitude"`
	Longitude    *float64 `json:"longitude"`
}

func (p Profile) Validate() map[string]string {
	validationErrors := make(map[string]string)

	switch {
	case strings.TrimSpace(p.Name) == "":
		validationErrors["name"] = "must be provided"
	case utf8.RuneCountInString(p.Name) > 120:
		validationErrors["name"] = "must not be more than 120 characters long"
	}

	if p.Description != nil && len(*p.Description) > 65535 {
		validationErrors["description"] = "must not be more than 65535 bytes long"
	}
	if p.Address != nil && utf8.RuneCountInString(*p.Address) > 255 {
		validationErrors["address"] = "must not be more than 255 characters long"
	}
	if p.WalkInPolicy != nil && utf8.RuneCountInString(*p.WalkInPolicy) > 500 {
		validationErrors["walk_in_policy"] = "must not be more than 500 characters long"
	}

	if p.Timezone == "" || p.Timezone == "Local" || len(p.Timezone) > 64 {
		validationErrors["timezone"] = "must be a valid IANA timezone"
	} else if _, err := time.LoadLocation(p.Timezone); err != nil {
		validationErrors["timezone"] = "must be a valid IANA timezone"
	}

	if (p.Latitude == nil) != (p.Longitude == nil) {
		validationErrors["coordinates"] = "latitude and longitude must be provided together"
	}
	if p.Latitude != nil && (math.IsNaN(*p.Latitude) || *p.Latitude < -90 || *p.Latitude > 90) {
		validationErrors["latitude"] = "must be a finite number between -90 and 90"
	}
	if p.Longitude != nil && (math.IsNaN(*p.Longitude) || *p.Longitude < -180 || *p.Longitude > 180) {
		validationErrors["longitude"] = "must be a finite number between -180 and 180"
	}

	if len(validationErrors) == 0 {
		return nil
	}
	return validationErrors
}
