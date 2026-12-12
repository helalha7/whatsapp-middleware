package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/account"
	"github.com/helalha7/whatsapp-middleware/internal/data"
	"github.com/helalha7/whatsapp-middleware/internal/httpx"
	"github.com/helalha7/whatsapp-middleware/internal/token"
	"golang.org/x/crypto/bcrypt"
)

type store interface {
	Insert(ctx context.Context, tenant *Tenant, owner account.Account) error
	Get(ctx context.Context, id int) (*Tenant, error)
	GetAll(ctx context.Context, filters data.Filters) ([]Tenant, data.Metadata, error)
	Update(ctx context.Context, tenant *Tenant) error
	Delete(ctx context.Context, id int) error
}

type handler struct {
	tenantsStore store
}

type tenantInput struct {
	Name               *string `json:"name"`
	WABAID             *string `json:"waba_id"`
	PhoneNumberID      *string `json:"phone_number_id"`
	DisplayPhoneNumber *string `json:"display_phone_number"`
	AccessToken        *string `json:"access_token"`
}

func RegisterRoutes(
	mux *http.ServeMux,
	tenantsStore store,
	tokens token.IdentityStore,
) {
	h := handler{
		tenantsStore: tenantsStore,
	}

	requireAdmin := func(next http.HandlerFunc) http.Handler {
		return token.Authenticate(tokens, token.RequireRole(account.RolePlatformAdmin, next))
	}

	mux.Handle("POST /v1/tenants", requireAdmin(h.Create))
	mux.Handle("GET /v1/tenants", requireAdmin(h.GetAll))
	mux.Handle("GET /v1/tenants/{id}", token.Authenticate(tokens, http.HandlerFunc(h.Get)))
	mux.Handle("PATCH /v1/tenants/{id}", token.Authenticate(tokens, http.HandlerFunc(h.Update)))
	mux.Handle("DELETE /v1/tenants/{id}", requireAdmin(h.Delete))
}

func (h *handler) Create(
	w http.ResponseWriter,
	r *http.Request,
) {
	var input struct {
		tenantInput
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := httpx.ReadJSON(w, r, &input); err != nil {
		httpx.ErrorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}

	tenant := &Tenant{}
	input.applyTo(tenant)
	owner := account.Account{Username: strings.TrimSpace(input.Username)}
	validationErrors := tenant.Validate()
	if validationErrors == nil {
		validationErrors = make(map[string]string)
	}
	if err := owner.ValidateUsername(); err != nil {
		validationErrors["username"] = err.Error()
	}
	if input.Password == "" {
		validationErrors["password"] = "must be provided"
	}
	if len(validationErrors) != 0 {
		httpx.ValidationFailedResponse(w, r, validationErrors)
		return
	}

	if err := owner.SetPassword(input.Password); err != nil {
		switch {
		case errors.Is(err, account.ErrPasswordTooShort), errors.Is(err, bcrypt.ErrPasswordTooLong):
			httpx.ValidationFailedResponse(w, r, map[string]string{"password": err.Error()})
		default:
			httpx.ServerErrorResponse(w, r, err)
		}
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	if err := h.tenantsStore.Insert(ctx, tenant, owner); err != nil {
		writeStoreError(w, r, err)
		return
	}

	header := make(http.Header)
	header.Set("Location", fmt.Sprintf("/v1/tenants/%d", tenant.ID))

	err := httpx.WriteJSON(
		w,
		http.StatusCreated,
		httpx.Envelope{"tenant": tenant},
		header,
	)
	if err != nil {
		httpx.ServerErrorResponse(w, r, err)
		return
	}
}

func (h *handler) GetAll(
	w http.ResponseWriter,
	r *http.Request,
) {
	page, err := httpx.ReadIntQuery(r, "page", 1)
	if err != nil {
		httpx.ErrorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}
	pageSize, err := httpx.ReadIntQuery(r, "page_size", 20)
	if err != nil {
		httpx.ErrorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}

	filters := data.Filters{
		Page:         page,
		PageSize:     pageSize,
		Sort:         httpx.ReadStringQuery(r, "sort", "id"),
		SortSafeList: []string{"id", "-id", "created_at", "-created_at", "name", "-name"},
	}
	if validationErrors := filters.Validate(); validationErrors != nil {
		httpx.ValidationFailedResponse(w, r, validationErrors)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tenants, metadata, err := h.tenantsStore.GetAll(ctx, filters)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}

	response := httpx.Envelope{"tenants": tenants, "metadata": metadata}
	if err := httpx.WriteJSON(w, http.StatusOK, response, nil); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}

func (h *handler) Get(
	w http.ResponseWriter,
	r *http.Request,
) {
	id, err := httpx.ReadIdParam(r)
	if err != nil {
		httpx.ResourceNotFoundResponse(w, r)
		return
	}
	if _, ok := authorizeTenant(w, r, id); !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tenant, err := h.tenantsStore.Get(ctx, id)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}

	err = httpx.WriteJSON(
		w,
		http.StatusOK,
		httpx.Envelope{"tenant": tenant},
		nil,
	)
	if err != nil {
		httpx.ServerErrorResponse(w, r, err)
		return
	}
}

func (h *handler) Update(
	w http.ResponseWriter,
	r *http.Request,
) {
	id, err := httpx.ReadIdParam(r)
	if err != nil {
		httpx.ResourceNotFoundResponse(w, r)
		return
	}
	role, ok := authorizeTenant(w, r, id)
	if !ok {
		return
	}

	input, ok := readTenantUpdate(w, r, role)
	if !ok {
		return
	}
	if input == (tenantInput{}) {
		httpx.ErrorResponse(w, r, http.StatusUnprocessableEntity, "provide at least one tenant field to update")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tenant, err := h.tenantsStore.Get(ctx, id)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}

	input.applyTo(tenant)
	if validationErrors := tenant.validate(input.AccessToken != nil); validationErrors != nil {
		httpx.ValidationFailedResponse(w, r, validationErrors)
		return
	}
	if err := h.tenantsStore.Update(ctx, tenant); err != nil {
		writeStoreError(w, r, err)
		return
	}

	if err := httpx.WriteJSON(w, http.StatusOK, httpx.Envelope{"tenant": tenant}, nil); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}

func (h *handler) Delete(
	w http.ResponseWriter,
	r *http.Request,
) {
	id, err := httpx.ReadIdParam(r)
	if err != nil {
		httpx.ResourceNotFoundResponse(w, r)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	if err := h.tenantsStore.Delete(ctx, id); err != nil {
		writeStoreError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func authorizeTenant(w http.ResponseWriter, r *http.Request, id int) (account.Role, bool) {
	identity, ok := token.IdentityFromContext(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		httpx.ErrorResponse(w, r, http.StatusUnauthorized, "a valid bearer token is required")
		return "", false
	}

	switch identity.Role {
	case account.RolePlatformAdmin:
		return identity.Role, true
	case account.RoleTenantOwner:
		if identity.TenantID != nil && *identity.TenantID == id {
			return identity.Role, true
		}
	}

	httpx.ResourceNotFoundResponse(w, r)
	return "", false
}

func readTenantUpdate(w http.ResponseWriter, r *http.Request, role account.Role) (tenantInput, bool) {
	if role == account.RolePlatformAdmin {
		var input tenantInput
		if err := httpx.ReadJSON(w, r, &input); err != nil {
			httpx.ErrorResponse(w, r, http.StatusBadRequest, err.Error())
			return tenantInput{}, false
		}
		return input, true
	}

	// Recognize admin-only fields so their presence is forbidden even when they are null.
	var input struct {
		Name               *string         `json:"name"`
		WABAID             json.RawMessage `json:"waba_id"`
		PhoneNumberID      json.RawMessage `json:"phone_number_id"`
		DisplayPhoneNumber json.RawMessage `json:"display_phone_number"`
		AccessToken        json.RawMessage `json:"access_token"`
	}
	if err := httpx.ReadJSON(w, r, &input); err != nil {
		httpx.ErrorResponse(w, r, http.StatusBadRequest, err.Error())
		return tenantInput{}, false
	}
	if input.WABAID != nil || input.PhoneNumberID != nil || input.DisplayPhoneNumber != nil || input.AccessToken != nil {
		httpx.ErrorResponse(w, r, http.StatusForbidden, "tenant owners can only update the tenant name")
		return tenantInput{}, false
	}
	return tenantInput{Name: input.Name}, true
}

func (input tenantInput) applyTo(tenant *Tenant) {
	if input.Name != nil {
		tenant.Name = *input.Name
	}
	if input.WABAID != nil {
		tenant.WABAID = *input.WABAID
	}
	if input.PhoneNumberID != nil {
		tenant.PhoneNumberID = *input.PhoneNumberID
	}
	if input.DisplayPhoneNumber != nil {
		tenant.DisplayPhoneNumber = *input.DisplayPhoneNumber
	}
	if input.AccessToken != nil {
		tenant.AccessToken = *input.AccessToken
	}
}

func writeStoreError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, data.ErrRecordNotFound):
		httpx.ResourceNotFoundResponse(w, r)
	case errors.Is(err, data.ErrDuplicateRecord):
		httpx.DuplicateRecordResponse(w, r)
	case errors.Is(err, data.ErrEditConflict):
		httpx.ErrorResponse(w, r, http.StatusConflict, "the tenant changed before the update could be saved")
	default:
		httpx.ServerErrorResponse(w, r, err)
	}
}
