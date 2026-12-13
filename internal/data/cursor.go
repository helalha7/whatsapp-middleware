package data

import (
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Cursor marks a position in a list sorted by timestamp and ID.
type Cursor struct {
	Timestamp time.Time
	ID        int64
}

func (c Cursor) Encode() string {
	value := c.Timestamp.Format(time.RFC3339Nano) + "/" + strconv.FormatInt(c.ID, 10)
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}

func DecodeCursor(value string) (Cursor, error) {
	if len(value) > 128 {
		return Cursor{}, errors.New("invalid cursor")
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(value)
	if err != nil {
		return Cursor{}, errors.New("invalid cursor")
	}

	timestamp, id, _ := strings.Cut(string(raw), "/")
	parsedTime, timeErr := time.Parse(time.RFC3339Nano, timestamp)
	parsedID, idErr := strconv.ParseInt(id, 10, 64)
	if timeErr != nil || parsedTime.Year() < 1000 || idErr != nil || parsedID < 1 {
		return Cursor{}, errors.New("invalid cursor")
	}
	return Cursor{Timestamp: parsedTime, ID: parsedID}, nil
}
