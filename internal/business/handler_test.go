package business

import (
	"context"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/account"
	"github.com/helalha7/whatsapp-middleware/internal/data"
	"github.com/helalha7/whatsapp-middleware/internal/token"
)

type profileStoreStub map[int64]Profile

func (s profileStoreStub) Get(_ context.Context, tenantID int64) (*Profile, error) {
	profile, ok := s[tenantID]
	if !ok {
		return nil, data.ErrRecordNotFound
	}
	return &profile, nil
}

func (s profileStoreStub) Save(_ context.Context, profile Profile) (*Profile, bool, error) {
	_, exists := s[profile.TenantID]
	s[profile.TenantID] = profile
	return &profile, !exists, nil
}

type identityStoreStub map[[sha256.Size]byte]token.Identity

func (s identityStoreStub) GetIdentity(_ context.Context, hash [sha256.Size]byte) (*token.Identity, error) {
	identity, ok := s[hash]
	if !ok {
		return nil, data.ErrRecordNotFound
	}
	return &identity, nil
}

func TestBusinessProfileRoutes(t *testing.T) {
	tenantID := 7
	tokens := make(identityStoreStub)
	issue := func(identity token.Identity) string {
		t.Helper()
		plaintext, record, err := token.New(identity.Username, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		tokens[record.Hash] = identity
		return plaintext
	}
	ownerToken := issue(token.Identity{Username: "owner", Role: account.RoleTenantOwner, TenantID: &tenantID})
	adminToken := issue(token.Identity{Username: "admin", Role: account.RolePlatformAdmin})
	profiles := make(profileStoreStub)
	mux := http.NewServeMux()
	RegisterRoutes(mux, profiles, tokens)

	request := func(method, bearer, body string, wantStatus int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, profilePath, strings.NewReader(body))
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		if response.Code != wantStatus {
			t.Fatalf("%s returned %d, want %d: %s", method, response.Code, wantStatus, response.Body.String())
		}
		return response
	}

	request(http.MethodGet, "", "", http.StatusUnauthorized)
	request(http.MethodPut, adminToken, `{"name":"Example Barbershop"}`, http.StatusForbidden)
	request(http.MethodGet, ownerToken, "", http.StatusNotFound)
	request(http.MethodPut, ownerToken, `{"name":"Example Barbershop","tenant_id":8}`, http.StatusBadRequest)
	request(http.MethodPut, ownerToken, `{"name":"Example Barbershop","latitude":31.5}`, http.StatusUnprocessableEntity)
	if len(profiles) != 0 {
		t.Fatal("a rejected request created a profile")
	}

	created := request(http.MethodPut, ownerToken, `{"name":"Example Barbershop"}`, http.StatusCreated)
	if created.Header().Get("Location") != profilePath {
		t.Error("profile creation did not return its location")
	}
	if profile := profiles[int64(tenantID)]; profile.Name != "Example Barbershop" || profile.Timezone != DefaultTimezone {
		t.Error("profile creation did not use the owner tenant ID, business name, and default timezone")
	}

	request(http.MethodPut, ownerToken, `{"name":"Example Barbershop","timezone":"UTC"}`, http.StatusOK)
	response := request(http.MethodGet, ownerToken, "", http.StatusOK)
	if !strings.Contains(response.Body.String(), `"timezone":"UTC"`) {
		t.Error("updated timezone was not returned")
	}
}
