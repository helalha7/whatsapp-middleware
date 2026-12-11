package token

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/account"
	"github.com/helalha7/whatsapp-middleware/internal/data"
)

type identityLookup func(ctx context.Context, hash [sha256.Size]byte) (*Identity, error)

func (f identityLookup) GetIdentity(ctx context.Context, hash [sha256.Size]byte) (*Identity, error) {
	return f(ctx, hash)
}

func TestPlatformAdminMiddleware(t *testing.T) {
	plaintext, token, err := New("test-user", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	bearer := "Bearer " + plaintext
	tests := []struct {
		name          string
		authorization string
		role          account.Role
		lookupErr     error
		want          int
	}{
		{name: "no bearer token", want: http.StatusUnauthorized},
		{name: "malformed bearer token", authorization: "Bearer invalid", want: http.StatusUnauthorized},
		{name: "unknown, expired, or revoked token", authorization: bearer, lookupErr: data.ErrRecordNotFound, want: http.StatusUnauthorized},
		{name: "database error", authorization: bearer, lookupErr: errors.New("database unavailable"), want: http.StatusInternalServerError},
		{name: "tenant owner", authorization: bearer, role: account.RoleTenantOwner, want: http.StatusForbidden},
		{name: "platform admin", authorization: bearer, role: account.RolePlatformAdmin, want: http.StatusNoContent},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lookup := identityLookup(func(_ context.Context, hash [sha256.Size]byte) (*Identity, error) {
				if tt.authorization != bearer || hash != token.Hash {
					t.Fatal("middleware looked up an invalid or incorrect token")
				}
				if tt.lookupErr != nil {
					return nil, tt.lookupErr
				}
				return &Identity{Username: token.Username, Role: tt.role}, nil
			})
			protected := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				identity, ok := r.Context().Value(identityKey{}).(Identity)
				if !ok || identity.Username != token.Username || identity.Role != account.RolePlatformAdmin {
					t.Fatal("authenticated account was not passed to the handler")
				}
				if err := r.Context().Err(); err != nil {
					t.Fatalf("handler received a canceled context: %v", err)
				}
				w.WriteHeader(http.StatusNoContent)
			})

			req := httptest.NewRequest(http.MethodGet, "/v1/tenants", nil)
			req.Header.Set("Authorization", tt.authorization)
			response := httptest.NewRecorder()
			Authenticate(lookup, RequireRole(account.RolePlatformAdmin, protected)).ServeHTTP(response, req)
			if response.Code != tt.want {
				t.Fatalf("got %d, want %d", response.Code, tt.want)
			}
			if tt.want == http.StatusUnauthorized && response.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Error("missing bearer authentication challenge")
			}
		})
	}
}
