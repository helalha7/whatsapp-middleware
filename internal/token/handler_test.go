package token

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/account"
	"github.com/helalha7/whatsapp-middleware/internal/data"
)

type loginStub struct {
	owner *account.Account
	saved *Token
}

func (s *loginStub) GetByUsername(_ context.Context, username string) (*account.Account, error) {
	if s.owner.Username != username {
		return nil, data.ErrRecordNotFound
	}
	return s.owner, nil
}

func (s *loginStub) Insert(_ context.Context, token Token, verifiedPasswordHash string) error {
	if token.Username != s.owner.Username || verifiedPasswordHash != s.owner.PasswordHash {
		return data.ErrRecordNotFound
	}
	s.saved = &token
	return nil
}

func (s *loginStub) Delete(_ context.Context, hash [sha256.Size]byte) error {
	if s.saved != nil && s.saved.Hash == hash {
		s.saved = nil
	}
	return nil
}

func (s *loginStub) GetIdentity(_ context.Context, hash [sha256.Size]byte) (*Identity, error) {
	if s.saved == nil || s.saved.Hash != hash || !s.saved.ExpiresAt.After(time.Now()) {
		return nil, data.ErrRecordNotFound
	}
	return &Identity{Username: s.owner.Username, Role: s.owner.Role, TenantID: s.owner.TenantID}, nil
}

func TestTokenRoutes(t *testing.T) {
	tenantID := 4
	owner := &account.Account{Username: "demo-user", Role: account.RoleTenantOwner, TenantID: &tenantID}
	if err := owner.SetPassword("example-password"); err != nil {
		t.Fatal(err)
	}
	store := &loginStub{owner: owner}
	mux := http.NewServeMux()
	if err := RegisterRoutes(mux, store, store); err != nil {
		t.Fatal(err)
	}

	login := func(body string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/v1/tokens", strings.NewReader(body)))
		return response
	}

	unknown := login(`{"username":"unknown","password":"example-password"}`)
	wrong := login(`{"username":"demo-user","password":"wrong-password"}`)
	if unknown.Code != http.StatusUnauthorized || wrong.Code != http.StatusUnauthorized ||
		unknown.Body.String() != wrong.Body.String() || store.saved != nil {
		t.Fatal("invalid credentials should return the same 401 without saving a token")
	}

	response := login(`{"username":"demo-user","password":"example-password"}`)
	if response.Code != http.StatusCreated || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("token creation returned %d, expected a non-cacheable 201", response.Code)
	}
	var issued struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &issued); err != nil {
		t.Fatal(err)
	}
	if issued.Token == "" || store.saved == nil || Hash(issued.Token) != store.saved.Hash ||
		!issued.ExpiresAt.Equal(store.saved.ExpiresAt) || !issued.ExpiresAt.After(time.Now()) {
		t.Fatal("the issued token did not match the stored record")
	}

	getAccount := func(bearer string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/v1/accounts/me", nil)
		req.Header.Set("Authorization", bearer)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		return response
	}
	bearer := "Bearer " + issued.Token
	if got := getAccount(bearer); got.Code != http.StatusOK || got.Header().Get("Cache-Control") != "no-store" ||
		got.Body.String() != `{"role":"tenant_owner","tenant_id":4,"username":"demo-user"}` {
		t.Fatalf("unexpected tenant account response: %d %s", got.Code, got.Body.String())
	}
	owner.Role = account.RolePlatformAdmin
	owner.TenantID = nil
	if got := getAccount(bearer); got.Code != http.StatusOK ||
		got.Body.String() != `{"role":"platform_admin","tenant_id":null,"username":"demo-user"}` {
		t.Fatalf("unexpected admin account response: %d %s", got.Code, got.Body.String())
	}
	if got := getAccount(""); got.Code != http.StatusUnauthorized {
		t.Fatalf("account response without token: %d", got.Code)
	}

	revoke := func(authorization string) int {
		req := httptest.NewRequest(http.MethodDelete, "/v1/tokens/current", nil)
		req.Header.Set("Authorization", authorization)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		return response.Code
	}
	if got := revoke("Bearer invalid"); got != http.StatusUnauthorized || store.saved == nil {
		t.Fatalf("invalid bearer token returned %d or revoked the token", got)
	}
	if got := revoke("Bearer " + issued.Token); got != http.StatusNoContent || store.saved != nil {
		t.Fatalf("revocation returned %d or failed to delete the token", got)
	}
	if got := getAccount(bearer); got.Code != http.StatusUnauthorized {
		t.Fatalf("account response with revoked token: %d", got.Code)
	}
}
