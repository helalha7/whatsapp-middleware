package business

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/account"
	"github.com/helalha7/whatsapp-middleware/internal/data"
	"github.com/helalha7/whatsapp-middleware/internal/httpx"
	"github.com/helalha7/whatsapp-middleware/internal/token"
)

const profilePath = "/v1/tenants/me/business"

type profileStore interface {
	Get(ctx context.Context, tenantID int64) (*Profile, error)
	Save(ctx context.Context, profile Profile) (*Profile, bool, error)
}

type handler struct {
	profiles profileStore
}

func RegisterRoutes(
	mux *http.ServeMux,
	profiles profileStore,
	tokens token.IdentityStore,
) {
	h := handler{
		profiles: profiles,
	}

	requireRole := func(role account.Role, next http.HandlerFunc) http.Handler {
		return token.Authenticate(tokens, token.RequireRole(role, next))
	}

	mux.Handle("GET "+profilePath, requireRole(account.RoleTenantOwner, h.Get))
	mux.Handle("PUT "+profilePath, requireRole(account.RoleTenantOwner, h.Put))
}

func (h *handler) Get(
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

	profile, err := h.profiles.Get(ctx, int64(*identity.TenantID))
	switch {
	case errors.Is(err, data.ErrRecordNotFound):
		httpx.ResourceNotFoundResponse(w, r)
		return
	case err != nil:
		httpx.ServerErrorResponse(w, r, err)
		return
	}

	if err := httpx.WriteJSON(w, http.StatusOK, httpx.Envelope{"business": profile}, nil); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}

func (h *handler) Put(
	w http.ResponseWriter,
	r *http.Request,
) {
	identity, _ := token.IdentityFromContext(r.Context())
	if identity.TenantID == nil {
		httpx.ResourceNotFoundResponse(w, r)
		return
	}

	var profile Profile
	if err := httpx.ReadJSON(w, r, &profile); err != nil {
		httpx.ErrorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}
	profile.TenantID = int64(*identity.TenantID)
	profile.Name = strings.TrimSpace(profile.Name)
	if profile.Timezone == "" {
		profile.Timezone = DefaultTimezone
	}
	if validationErrors := profile.Validate(); validationErrors != nil {
		httpx.ValidationFailedResponse(w, r, validationErrors)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	saved, created, err := h.profiles.Save(ctx, profile)
	switch {
	case errors.Is(err, data.ErrRecordNotFound):
		httpx.ResourceNotFoundResponse(w, r)
		return
	case err != nil:
		httpx.ServerErrorResponse(w, r, err)
		return
	}

	status := http.StatusOK
	var header http.Header
	if created {
		status = http.StatusCreated
		header = http.Header{"Location": {profilePath}}
	}
	if err := httpx.WriteJSON(w, status, httpx.Envelope{"business": saved}, header); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}
