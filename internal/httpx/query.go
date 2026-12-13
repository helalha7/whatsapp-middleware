package httpx

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/helalha7/whatsapp-middleware/internal/data"
)

func ReadStringQuery(
	r *http.Request,
	key string,
	defaultValue string,
) string {
	value := r.URL.Query().Get(key)
	if value == "" {
		return defaultValue
	}
	return value
}

func ReadIntQuery(
	r *http.Request,
	key string,
	defaultValue int,
) (int, error) {
	value := r.URL.Query().Get(key)
	if value == "" {
		return defaultValue, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("query parameter %q must be an integer", key)
	}
	return parsed, nil
}

func ReadCursorPage(r *http.Request) (int, *data.Cursor, error) {
	limit, err := ReadIntQuery(r, "limit", 20)
	if err != nil {
		return 0, nil, err
	}
	if limit < 1 || limit > data.MaxPageSize {
		return 0, nil, fmt.Errorf("query parameter %q must be between 1 and %d", "limit", data.MaxPageSize)
	}

	value := ReadStringQuery(r, "cursor", "")
	if value == "" {
		return limit, nil, nil
	}
	parsed, err := data.DecodeCursor(value)
	if err != nil {
		return 0, nil, err
	}
	return limit, &parsed, nil
}
