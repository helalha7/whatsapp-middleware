package message

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/account"
	"github.com/helalha7/whatsapp-middleware/internal/conversation"
	"github.com/helalha7/whatsapp-middleware/internal/data"
	"github.com/helalha7/whatsapp-middleware/internal/httpx"
	"github.com/helalha7/whatsapp-middleware/internal/token"
)

const conversationsPath = "/v1/tenants/me/conversations"

type messageReader interface {
	ListByConversation(ctx context.Context, tenantID, conversationID int64, before *data.Cursor, limit int) ([]Message, error)
}

type conversationReader interface {
	Get(ctx context.Context, tenantID, conversationID int64) (*conversation.Conversation, error)
}

type handler struct {
	messages      messageReader
	conversations conversationReader
}

func RegisterRoutes(
	mux *http.ServeMux,
	messages messageReader,
	conversations conversationReader,
	tokens token.IdentityStore,
) {
	h := handler{
		messages:      messages,
		conversations: conversations,
	}

	mux.Handle(
		"GET "+conversationsPath+"/{conversationId}/messages",
		token.Authenticate(tokens, token.RequireRole(account.RoleTenantOwner, http.HandlerFunc(h.List))),
	)
}

func (h *handler) List(
	w http.ResponseWriter,
	r *http.Request,
) {
	identity, _ := token.IdentityFromContext(r.Context())
	id, err := httpx.ReadInt64IDParam(r, "conversationId")
	if err != nil || identity.TenantID == nil {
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
	tenantID := int64(*identity.TenantID)

	messages, err := h.messages.ListByConversation(ctx, tenantID, id, before, limit+1)
	if err != nil {
		httpx.ServerErrorResponse(w, r, err)
		return
	}

	// A tenant-scoped query can be empty because the conversation is missing
	// or because there are no messages at this position.
	if len(messages) == 0 {
		_, err := h.conversations.Get(ctx, tenantID, id)
		switch {
		case errors.Is(err, data.ErrRecordNotFound):
			httpx.ResourceNotFoundResponse(w, r)
			return
		case err != nil:
			httpx.ServerErrorResponse(w, r, err)
			return
		}
	}

	var nextCursor *string
	if len(messages) > limit {
		// The extra row is the oldest; pages are returned in chronological order.
		messages = messages[1:]
		first := messages[0]
		cursor := data.Cursor{Timestamp: first.CreatedAt, ID: first.ID}.Encode()
		nextCursor = &cursor
	}
	response := httpx.Envelope{"messages": messages, "next_cursor": nextCursor}
	if err := httpx.WriteJSON(w, http.StatusOK, response, nil); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}
