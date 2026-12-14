package service

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/account"
	"github.com/helalha7/whatsapp-middleware/internal/data"
	"github.com/helalha7/whatsapp-middleware/internal/httpx"
	"github.com/helalha7/whatsapp-middleware/internal/token"
)

const (
	servicesPath   = "/v1/tenants/me/services"
	requestTimeout = 5 * time.Second
)

type serviceStore interface {
	Insert(ctx context.Context, service *Service) error
	Get(ctx context.Context, tenantID, serviceID int64) (*Service, error)
	ListByTenant(ctx context.Context, tenantID int64, activeOnly bool) ([]Service, error)
	Update(ctx context.Context, service *Service) error
	GetSchedule(ctx context.Context, tenantID, serviceID int64) (*Schedule, error)
	ReplaceSchedule(ctx context.Context, tenantID, serviceID int64, schedule *Schedule) error
}

type handler struct {
	services serviceStore
}

func RegisterRoutes(
	mux *http.ServeMux,
	services serviceStore,
	tokens token.IdentityStore,
) {
	h := handler{
		services: services,
	}

	requireRole := func(role account.Role, next http.HandlerFunc) http.Handler {
		return token.Authenticate(tokens, token.RequireRole(role, next))
	}

	mux.Handle("GET "+servicesPath, requireRole(account.RoleTenantOwner, h.List))
	mux.Handle("POST "+servicesPath, requireRole(account.RoleTenantOwner, h.Create))
	mux.Handle("GET "+servicesPath+"/{serviceId}", requireRole(account.RoleTenantOwner, h.Get))
	mux.Handle("PATCH "+servicesPath+"/{serviceId}", requireRole(account.RoleTenantOwner, h.Update))
	mux.Handle("GET "+servicesPath+"/{serviceId}/hours", requireRole(account.RoleTenantOwner, h.GetHours))
	mux.Handle("PUT "+servicesPath+"/{serviceId}/hours", requireRole(account.RoleTenantOwner, h.ReplaceHours))
}

func (h *handler) List(
	w http.ResponseWriter,
	r *http.Request,
) {
	tenantID, ok := readTenantID(w, r)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	services, err := h.services.ListByTenant(ctx, tenantID, false)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}

	if err := httpx.WriteJSON(w, http.StatusOK, httpx.Envelope{"services": services}, nil); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}

func (h *handler) Create(
	w http.ResponseWriter,
	r *http.Request,
) {
	tenantID, ok := readTenantID(w, r)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	var input struct {
		Name            string  `json:"name"`
		Description     *string `json:"description"`
		DurationMinutes int     `json:"duration_minutes"`
		Price           string  `json:"price"`
	}
	if err := httpx.ReadJSON(w, r, &input); err != nil {
		httpx.ErrorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}

	service := Service{
		TenantID:        tenantID,
		Name:            input.Name,
		Description:     input.Description,
		DurationMinutes: input.DurationMinutes,
		Price:           input.Price,
	}
	if !validateServiceInput(w, r, &service) {
		return
	}
	if err := h.services.Insert(ctx, &service); err != nil {
		writeStoreError(w, r, err)
		return
	}

	header := http.Header{"Location": {servicesPath + "/" + strconv.FormatInt(service.ID, 10)}}
	if err := httpx.WriteJSON(w, http.StatusCreated, httpx.Envelope{"service": service}, header); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}

func (h *handler) Get(
	w http.ResponseWriter,
	r *http.Request,
) {
	tenantID, serviceID, ok := readServiceScope(w, r)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	service, err := h.services.Get(ctx, tenantID, serviceID)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}

	if err := httpx.WriteJSON(w, http.StatusOK, httpx.Envelope{"service": service}, nil); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}

func (h *handler) Update(
	w http.ResponseWriter,
	r *http.Request,
) {
	tenantID, serviceID, ok := readServiceScope(w, r)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	var input serviceUpdateInput
	if err := httpx.ReadJSON(w, r, &input); err != nil {
		httpx.ErrorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}
	if !validateVersion(w, r, input.Version) {
		return
	}
	if input.empty() {
		httpx.ValidationFailedResponse(w, r, map[string]string{"service": "provide at least one service field to update"})
		return
	}
	var description *string
	if input.Description != nil {
		if err := json.Unmarshal(input.Description, &description); err != nil {
			httpx.ErrorResponse(w, r, http.StatusBadRequest, "description must be a string or null")
			return
		}
	}

	service, err := h.services.Get(ctx, tenantID, serviceID)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	if service.Version != input.Version {
		writeStoreError(w, r, data.ErrEditConflict)
		return
	}

	input.applyTo(service, description)
	if !validateServiceInput(w, r, service) {
		return
	}
	if err := h.services.Update(ctx, service); err != nil {
		writeStoreError(w, r, err)
		return
	}

	if err := httpx.WriteJSON(w, http.StatusOK, httpx.Envelope{"service": service}, nil); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}

func (h *handler) GetHours(
	w http.ResponseWriter,
	r *http.Request,
) {
	tenantID, serviceID, ok := readServiceScope(w, r)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	schedule, err := h.services.GetSchedule(ctx, tenantID, serviceID)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}

	if err := httpx.WriteJSON(w, http.StatusOK, httpx.Envelope{"schedule": schedule}, nil); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}

func (h *handler) ReplaceHours(
	w http.ResponseWriter,
	r *http.Request,
) {
	tenantID, serviceID, ok := readServiceScope(w, r)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	var input struct {
		Version   int          `json:"version"`
		Intervals []hoursInput `json:"intervals"`
	}
	if err := httpx.ReadJSON(w, r, &input); err != nil {
		httpx.ErrorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}
	if !validateVersion(w, r, input.Version) {
		return
	}
	intervals, err := parseIntervals(input.Intervals)
	if err != nil {
		httpx.ValidationFailedResponse(w, r, map[string]string{"intervals": err.Error()})
		return
	}

	schedule := Schedule{Version: input.Version, Intervals: intervals}
	if err := h.services.ReplaceSchedule(ctx, tenantID, serviceID, &schedule); err != nil {
		writeStoreError(w, r, err)
		return
	}

	if err := httpx.WriteJSON(w, http.StatusOK, httpx.Envelope{"schedule": schedule}, nil); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}
