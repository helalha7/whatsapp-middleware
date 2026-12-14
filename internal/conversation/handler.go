package conversation

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/account"
	"github.com/helalha7/whatsapp-middleware/internal/data"
	"github.com/helalha7/whatsapp-middleware/internal/httpx"
	"github.com/helalha7/whatsapp-middleware/internal/token"
)

const conversationsPath = "/v1/tenants/me/conversations"

type conversationReader interface {
	Get(ctx context.Context, tenantID, conversationID int64) (*Conversation, error)
	ListByTenant(ctx context.Context, tenantID int64, before *data.Cursor, limit int) ([]Summary, error)
}

type handler struct {
	conversations conversationReader
}

func RegisterRoutes(
	mux *http.ServeMux,
	conversations conversationReader,
	tokens token.IdentityStore,
) {
	h := handler{
		conversations: conversations,
	}

	requireRole := func(role account.Role, next http.HandlerFunc) http.Handler {
		return token.Authenticate(tokens, token.RequireRole(role, next))
	}

	mux.Handle("GET "+conversationsPath, requireRole(account.RoleTenantOwner, h.List))
	mux.Handle("GET "+conversationsPath+"/{conversationId}", requireRole(account.RoleTenantOwner, h.Get))
}

func (h *handler) List(
	w http.ResponseWriter,
	r *http.Request,
) {
	identity, _ := token.IdentityFromContext(r.Context())
	if identity.TenantID == nil {
		httpx.ResourceNotFoundResponse(w, r)
		return
	}

	limit, before, err := httpx.ReadCursorPage(r)
	if err != nil {
		httpx.ErrorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	conversations, err := h.conversations.ListByTenant(ctx, int64(*identity.TenantID), before, limit+1)
	if err != nil {
		httpx.ServerErrorResponse(w, r, err)
		return
	}

	var nextCursor *string
	if len(conversations) > limit {
		conversations = conversations[:limit]
		last := conversations[limit-1]
		activityAt := last.CreatedAt
		if last.LastMessageAt != nil {
			activityAt = *last.LastMessageAt
		}
		cursor := data.Cursor{Timestamp: activityAt, ID: last.ID}.Encode()
		nextCursor = &cursor
	}
	response := httpx.Envelope{"conversations": conversations, "next_cursor": nextCursor}
	if err := httpx.WriteJSON(w, http.StatusOK, response, nil); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}

func (h *handler) Get(
	w http.ResponseWriter,
	r *http.Request,
) {
	identity, _ := token.IdentityFromContext(r.Context())
	id, err := httpx.ReadInt64IDParam(r, "conversationId")
	if err != nil || identity.TenantID == nil {
		httpx.ResourceNotFoundResponse(w, r)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	conversation, err := h.conversations.Get(ctx, int64(*identity.TenantID), id)
	switch {
	case errors.Is(err, data.ErrRecordNotFound):
		httpx.ResourceNotFoundResponse(w, r)
		return
	case err != nil:
		httpx.ServerErrorResponse(w, r, err)
		return
	}

	if err := httpx.WriteJSON(w, http.StatusOK, httpx.Envelope{"conversation": conversation}, nil); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}
