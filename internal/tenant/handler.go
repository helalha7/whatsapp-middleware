package tenant

import (
	"context"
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

const tenantsPath = "/v1/tenants"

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

func RegisterRoutes(
	mux *http.ServeMux,
	tenantsStore store,
	tokens token.IdentityStore,
) {
	h := handler{
		tenantsStore: tenantsStore,
	}

	requireRole := func(role account.Role, next http.HandlerFunc) http.Handler {
		return token.Authenticate(tokens, token.RequireRole(role, next))
	}

	mux.Handle("POST "+tenantsPath, requireRole(account.RolePlatformAdmin, h.Create))
	mux.Handle("GET "+tenantsPath, requireRole(account.RolePlatformAdmin, h.GetAll))
	mux.Handle("GET "+tenantsPath+"/{id}", requireRole(account.RolePlatformAdmin, h.Get))
	mux.Handle("PATCH "+tenantsPath+"/{id}", requireRole(account.RolePlatformAdmin, h.Update))
	mux.Handle("DELETE "+tenantsPath+"/{id}", requireRole(account.RolePlatformAdmin, h.Delete))

	mux.Handle("GET "+tenantsPath+"/me", requireRole(account.RoleTenantOwner, h.GetMe))
	mux.Handle("PATCH "+tenantsPath+"/me", requireRole(account.RoleTenantOwner, h.UpdateMe))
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
	header.Set("Location", fmt.Sprintf("%s/%d", tenantsPath, tenant.ID))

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
	var input tenantInput
	if err := httpx.ReadJSON(w, r, &input); err != nil {
		httpx.ErrorResponse(w, r, http.StatusBadRequest, err.Error())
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

func (h *handler) GetMe(
	w http.ResponseWriter,
	r *http.Request,
) {
	identity, _ := token.IdentityFromContext(r.Context())
	if identity.TenantID == nil {
		httpx.ResourceNotFoundResponse(w, r)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tenant, err := h.tenantsStore.Get(ctx, *identity.TenantID)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}

	if err := httpx.WriteJSON(w, http.StatusOK, httpx.Envelope{"tenant": tenant}, nil); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}

func (h *handler) UpdateMe(
	w http.ResponseWriter,
	r *http.Request,
) {
	identity, _ := token.IdentityFromContext(r.Context())
	if identity.TenantID == nil {
		httpx.ResourceNotFoundResponse(w, r)
		return
	}

	var input struct {
		Name *string `json:"name"`
	}
	if err := httpx.ReadJSON(w, r, &input); err != nil {
		httpx.ErrorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}
	if input.Name == nil {
		httpx.ValidationFailedResponse(w, r, map[string]string{"name": "must be provided"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tenant, err := h.tenantsStore.Get(ctx, *identity.TenantID)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}

	tenant.Name = *input.Name
	if validationErrors := tenant.validate(false); validationErrors != nil {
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
