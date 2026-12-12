package token

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"github.com/helalha7/whatsapp-middleware/internal/account"
	"github.com/helalha7/whatsapp-middleware/internal/data"
	"github.com/helalha7/whatsapp-middleware/internal/httpx"
)

type Identity struct {
	Username string
	Role     account.Role
	TenantID *int
}

type identityKey struct{}

func IdentityFromContext(ctx context.Context) (Identity, bool) {
	identity, ok := ctx.Value(identityKey{}).(Identity)
	return identity, ok
}

type IdentityStore interface {
	GetIdentity(ctx context.Context, hash [sha256.Size]byte) (*Identity, error)
}

func Authenticate(tokens IdentityStore, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		plaintext, ok := readBearerToken(r)
		if !ok {
			authenticationRequired(w, r)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
		identity, err := tokens.GetIdentity(ctx, Hash(plaintext))
		cancel()
		switch {
		case errors.Is(err, data.ErrRecordNotFound):
			authenticationRequired(w, r)
			return
		case err != nil:
			httpx.ServerErrorResponse(w, r, err)
			return
		}

		ctx = context.WithValue(r.Context(), identityKey{}, *identity)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func RequireRole(role account.Role, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok := IdentityFromContext(r.Context())
		if !ok {
			authenticationRequired(w, r)
			return
		}
		if identity.Role != role {
			httpx.ErrorResponse(w, r, http.StatusForbidden, "insufficient permissions")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func authenticationRequired(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	httpx.ErrorResponse(w, r, http.StatusUnauthorized, "a valid bearer token is required")
}

func readBearerToken(r *http.Request) (string, bool) {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || len(parts[1]) != base64.RawURLEncoding.EncodedLen(secretSize) {
		return "", false
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	return parts[1], err == nil && len(decoded) == secretSize
}
