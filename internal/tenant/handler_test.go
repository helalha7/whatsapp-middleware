package tenant

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/account"
	"github.com/helalha7/whatsapp-middleware/internal/data"
	"github.com/helalha7/whatsapp-middleware/internal/token"
)

type stubStore struct {
	insert func(context.Context, *Tenant, account.Account) error
	get    func(context.Context, int) (*Tenant, error)
	getAll func(context.Context, data.Filters) ([]Tenant, data.Metadata, error)
	update func(context.Context, *Tenant) error
	delete func(context.Context, int) error
}

func (s *stubStore) Insert(ctx context.Context, tenant *Tenant, owner account.Account) error {
	if s.insert == nil {
		return nil
	}
	return s.insert(ctx, tenant, owner)
}

func (s *stubStore) Get(ctx context.Context, id int) (*Tenant, error) {
	if s.get == nil {
		return nil, nil
	}
	return s.get(ctx, id)
}

func (s *stubStore) GetAll(ctx context.Context, filters data.Filters) ([]Tenant, data.Metadata, error) {
	return s.getAll(ctx, filters)
}

func (s *stubStore) Update(ctx context.Context, tenant *Tenant) error {
	return s.update(ctx, tenant)
}

func (s *stubStore) Delete(ctx context.Context, id int) error {
	return s.delete(ctx, id)
}

func TestCreate(t *testing.T) {
	createdAt := time.Date(2026, time.November, 10, 12, 0, 0, 0, time.UTC)
	store := &stubStore{
		insert: func(_ context.Context, tenant *Tenant, owner account.Account) error {
			matches, err := owner.PasswordMatches("demo-password")
			if owner.Username != "demo1" || err != nil || !matches {
				t.Fatal("creation did not receive the owner username and password hash")
			}
			tenant.ID = 3
			tenant.CreatedAt = createdAt
			tenant.Version = 1
			return nil
		},
	}

	recorder := serveRequest(t, store, http.MethodPost, "/v1/tenants", validTenantJSON())

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d", http.StatusCreated, recorder.Code)
	}
	if location := recorder.Header().Get("Location"); location != "/v1/tenants/3" {
		t.Errorf("expected Location /v1/tenants/3, got %q", location)
	}
	if strings.Contains(recorder.Body.String(), "access_token") || strings.Contains(recorder.Body.String(), "secret-token") {
		t.Error("response exposed the access token")
	}
	if strings.Contains(recorder.Body.String(), "password") {
		t.Error("response exposed password information")
	}

	var response struct {
		Tenant Tenant `json:"tenant"`
	}
	decodeResponse(t, recorder, &response)
	if response.Tenant.ID != 3 || response.Tenant.Name != "Demo Business" {
		t.Errorf("unexpected tenant response: %+v", response.Tenant)
	}
}

func TestCreateRejectsInvalidTenant(t *testing.T) {
	insertCalled := false
	store := &stubStore{
		insert: func(context.Context, *Tenant, account.Account) error {
			insertCalled = true
			return nil
		},
	}

	recorder := serveRequest(t, store, http.MethodPost, "/v1/tenants", `{}`)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected status %d, got %d", http.StatusUnprocessableEntity, recorder.Code)
	}
	if insertCalled {
		t.Error("store Insert was called for an invalid tenant")
	}

	var response struct {
		Error map[string]string `json:"error"`
	}
	decodeResponse(t, recorder, &response)
	for _, field := range []string{"name", "waba_id", "phone_number_id", "display_phone_number", "access_token", "username", "password"} {
		if response.Error[field] == "" {
			t.Errorf("expected a validation error for %q", field)
		}
	}
}

func TestCreateRejectsMalformedJSON(t *testing.T) {
	recorder := serveRequest(t, &stubStore{}, http.MethodPost, "/v1/tenants", `{"name":`)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
	}
}

func TestCreateHandlesStoreErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{
			name:       "duplicate record",
			err:        data.ErrDuplicateRecord,
			wantStatus: http.StatusConflict,
		},
		{
			name:       "unexpected error",
			err:        errors.New("database unavailable"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &stubStore{
				insert: func(context.Context, *Tenant, account.Account) error {
					return tt.err
				},
			}
			recorder := serveRequest(t, store, http.MethodPost, "/v1/tenants", validTenantJSON())
			if recorder.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d", tt.wantStatus, recorder.Code)
			}
		})
	}
}

func TestGet(t *testing.T) {
	tenant := &Tenant{ID: 3, Name: "Demo Business"}

	tests := []struct {
		name       string
		path       string
		store      *stubStore
		wantStatus int
	}{
		{
			name: "returns tenant",
			path: "/v1/tenants/3",
			store: &stubStore{get: func(_ context.Context, id int) (*Tenant, error) {
				if id != 3 {
					t.Errorf("expected ID 3, got %d", id)
				}
				return tenant, nil
			}},
			wantStatus: http.StatusOK,
		},
		{
			name:       "rejects invalid ID",
			path:       "/v1/tenants/not-an-id",
			store:      &stubStore{},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "handles missing tenant",
			path: "/v1/tenants/99",
			store: &stubStore{get: func(context.Context, int) (*Tenant, error) {
				return nil, data.ErrRecordNotFound
			}},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "handles unexpected error",
			path: "/v1/tenants/3",
			store: &stubStore{get: func(context.Context, int) (*Tenant, error) {
				return nil, errors.New("database unavailable")
			}},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := serveRequest(t, tt.store, http.MethodGet, tt.path, "")
			if recorder.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d", tt.wantStatus, recorder.Code)
			}
		})
	}
}

func TestGetAll(t *testing.T) {
	store := &stubStore{
		getAll: func(_ context.Context, filters data.Filters) ([]Tenant, data.Metadata, error) {
			if filters.Page != 2 || filters.PageSize != 20 || filters.Sort != "-name" || filters.Validate() != nil {
				t.Fatalf("unexpected filters: %+v", filters)
			}
			return []Tenant{{ID: 3, Name: "Demo Business"}}, data.CalculateMetadata(21, 2, 20), nil
		},
	}

	recorder := serveRequest(t, store, http.MethodGet, "/v1/tenants?page=2&sort=-name", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	var response struct {
		Tenants  []Tenant      `json:"tenants"`
		Metadata data.Metadata `json:"metadata"`
	}
	decodeResponse(t, recorder, &response)
	if len(response.Tenants) != 1 || response.Tenants[0].Name != "Demo Business" || response.Metadata.TotalRecords != 21 {
		t.Error("response did not include tenants and pagination metadata")
	}

	recorder = serveRequest(t, &stubStore{}, http.MethodGet, "/v1/tenants?sort=password_hash", "")
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected status %d, got %d for invalid sort", http.StatusUnprocessableEntity, recorder.Code)
	}
}

func TestUpdate(t *testing.T) {
	store := &stubStore{
		get: func(_ context.Context, id int) (*Tenant, error) {
			return &Tenant{
				ID:                 id,
				Version:            2,
				Name:               "Demo Business",
				WABAID:             "2161887421343402",
				PhoneNumberID:      "1257434784125832",
				DisplayPhoneNumber: "15552050459",
			}, nil
		},
		update: func(_ context.Context, tenant *Tenant) error {
			if tenant.ID != 3 || tenant.Version != 2 || tenant.Name != "New Name" || tenant.WABAID != "2161887421343402" {
				t.Error("update did not preserve omitted tenant fields")
			}
			if tenant.AccessToken != "" {
				t.Error("update should leave the omitted access token for the store to preserve")
			}
			return nil
		},
	}

	recorder := serveRequest(t, store, http.MethodPatch, "/v1/tenants/3", `{"name":"New Name"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}

	recorder = serveRequest(t, store, http.MethodPatch, "/v1/tenants/3", `{"name":""}`)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected status %d, got %d for empty name", http.StatusUnprocessableEntity, recorder.Code)
	}

	store.update = func(_ context.Context, tenant *Tenant) error {
		if tenant.WABAID != "new-waba" || tenant.AccessToken != "replacement-token" {
			t.Error("admin update did not apply the WhatsApp settings")
		}
		return nil
	}
	recorder = serveRequest(t, store, http.MethodPatch, "/v1/tenants/3", `{"waba_id":"new-waba","access_token":"replacement-token"}`)
	if recorder.Code != http.StatusOK || strings.Contains(recorder.Body.String(), "replacement-token") {
		t.Fatalf("expected a successful admin update without the access token, got %d", recorder.Code)
	}

	store.update = func(context.Context, *Tenant) error { return data.ErrEditConflict }
	recorder = serveRequest(t, store, http.MethodPatch, "/v1/tenants/3", `{"name":"New Name"}`)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d for edit conflict", http.StatusConflict, recorder.Code)
	}
}

func TestDelete(t *testing.T) {
	store := &stubStore{
		delete: func(_ context.Context, id int) error {
			if id != 3 {
				return data.ErrRecordNotFound
			}
			return nil
		},
	}

	recorder := serveRequest(t, store, http.MethodDelete, "/v1/tenants/3", "")
	if recorder.Code != http.StatusNoContent || recorder.Body.Len() != 0 {
		t.Fatalf("expected empty %d response, got status %d", http.StatusNoContent, recorder.Code)
	}
	recorder = serveRequest(t, store, http.MethodDelete, "/v1/tenants/4", "")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d for missing tenant", http.StatusNotFound, recorder.Code)
	}
}

type stubIdentityStore struct {
	hash     [sha256.Size]byte
	identity token.Identity
}

func (s stubIdentityStore) GetIdentity(_ context.Context, hash [sha256.Size]byte) (*token.Identity, error) {
	if hash != s.hash {
		return nil, data.ErrRecordNotFound
	}
	return &s.identity, nil
}

func TestTenantRouteAuthorization(t *testing.T) {
	plaintext, record, err := token.New("test-user", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	tenantID := 3
	mux := http.NewServeMux()
	RegisterRoutes(mux, nil, stubIdentityStore{
		hash:     record.Hash,
		identity: token.Identity{Username: record.Username, Role: account.RoleTenantOwner, TenantID: &tenantID},
	})

	routes := []struct{ method, path string }{
		{http.MethodPost, "/v1/tenants"},
		{http.MethodGet, "/v1/tenants"},
		{http.MethodGet, "/v1/tenants/3"},
		{http.MethodPatch, "/v1/tenants/3"},
		{http.MethodDelete, "/v1/tenants/3"},
	}
	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			request := httptest.NewRequest(route.method, route.path, nil)
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("without a token: got %d, want %d", response.Code, http.StatusUnauthorized)
			}

			request.Header.Set("Authorization", "Bearer "+plaintext)
			response = httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("with a tenant-owner token: got %d, want %d", response.Code, http.StatusForbidden)
			}
		})
	}
}

func TestTenantSelfRoutesRequireTenantOwner(t *testing.T) {
	mux := http.NewServeMux()
	RegisterRoutes(mux, nil, stubIdentityStore{})
	for _, method := range []string{http.MethodGet, http.MethodPatch} {
		t.Run(method, func(t *testing.T) {
			request := httptest.NewRequest(method, "/v1/tenants/me", nil)
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("without a token: got %d, want %d", response.Code, http.StatusUnauthorized)
			}
			response = serveRequest(t, nil, method, "/v1/tenants/me", "")
			if response.Code != http.StatusForbidden {
				t.Fatalf("with a platform-admin token: got %d, want %d", response.Code, http.StatusForbidden)
			}
		})
	}
}

func TestTenantOwnerCanViewAndRenameOwnTenant(t *testing.T) {
	tenantID := 3
	owner := token.Identity{Username: "test-owner", Role: account.RoleTenantOwner, TenantID: &tenantID}
	business := Tenant{
		ID:                 tenantID,
		Version:            2,
		Name:               "Demo Business",
		WABAID:             "waba-1",
		PhoneNumberID:      "phone-1",
		DisplayPhoneNumber: "15550100123",
	}
	store := &stubStore{
		get: func(_ context.Context, id int) (*Tenant, error) {
			if id != business.ID {
				t.Fatalf("looked up tenant %d, want %d", id, business.ID)
			}
			tenant := business
			return &tenant, nil
		},
		update: func(_ context.Context, updated *Tenant) error {
			want := business
			want.Name = "New Name"
			if *updated != want {
				t.Error("owner update should change only the tenant name")
			}
			return nil
		},
	}

	response := serveRequestAs(t, store, owner, http.MethodGet, "/v1/tenants/me?id=4", "")
	if response.Code != http.StatusOK {
		t.Fatalf("owner GET: got %d, want %d", response.Code, http.StatusOK)
	}
	response = serveRequestAs(t, store, owner, http.MethodPatch, "/v1/tenants/me", `{"name":"New Name"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("owner PATCH: got %d, want %d", response.Code, http.StatusOK)
	}
	var result struct {
		Tenant Tenant `json:"tenant"`
	}
	decodeResponse(t, response, &result)
	if result.Tenant.Name != "New Name" {
		t.Errorf("response name: got %q, want New Name", result.Tenant.Name)
	}
}

func TestTenantOwnerCannotUpdateWhatsAppSettings(t *testing.T) {
	tenantID := 3
	owner := token.Identity{Username: "test-owner", Role: account.RoleTenantOwner, TenantID: &tenantID}
	for _, field := range []string{"tenant_id", "waba_id", "phone_number_id", "display_phone_number", "access_token"} {
		t.Run(field, func(t *testing.T) {
			body := `{"name":"New Name","` + field + `":null}`
			response := serveRequestAs(t, nil, owner, http.MethodPatch, "/v1/tenants/me", body)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("got %d, want %d", response.Code, http.StatusBadRequest)
			}
		})
	}
}

func serveRequest(t *testing.T, store store, method string, path string, body string) *httptest.ResponseRecorder {
	t.Helper()
	admin := token.Identity{Username: "test-admin", Role: account.RolePlatformAdmin}
	return serveRequestAs(t, store, admin, method, path, body)
}

func serveRequestAs(t *testing.T, store store, identity token.Identity, method string, path string, body string) *httptest.ResponseRecorder {
	t.Helper()

	plaintext, record, err := token.New(identity.Username, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	RegisterRoutes(mux, store, stubIdentityStore{hash: record.Hash, identity: identity})

	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+plaintext)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)

	return recorder
}

func decodeResponse(t *testing.T, recorder *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(recorder.Body.Bytes(), dst); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
}

func validTenantJSON() string {
	return `{
		"name":"Demo Business",
		"waba_id":"2161887421343402",
		"phone_number_id":"1257434784125832",
		"display_phone_number":"15552050459",
		"access_token":"secret-token",
		"username":"demo1",
		"password":"demo-password"
	}`
}
