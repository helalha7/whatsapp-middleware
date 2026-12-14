package listener

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/event"
	"github.com/helalha7/whatsapp-middleware/internal/httpx"
)

const (
	webhooksPath        = "/v1/webhooks"
	maxWebhookBodyBytes = 1 << 20
	webhookWorkTimeout  = 5 * time.Second
)

type inboundMessageRegistry interface {
	RegisterInboundMessage(ctx context.Context, wabaID string, messageID string) (bool, error)
	ReleaseInboundMessage(ctx context.Context, wabaID string, messageID string) error
}

type inboundPublisher interface {
	Publish(ctx context.Context, message event.InboundMessage) error
}

type handler struct {
	verifyToken      string
	appSecret        string
	messageRegistry  inboundMessageRegistry
	inboundPublisher inboundPublisher
}

func RegisterRoutes(
	mux *http.ServeMux,
	verifyToken string,
	appSecret string,
	messageRegistry inboundMessageRegistry,
	inboundPublisher inboundPublisher,
) {
	h := &handler{
		verifyToken:      verifyToken,
		appSecret:        appSecret,
		messageRegistry:  messageRegistry,
		inboundPublisher: inboundPublisher,
	}

	mux.HandleFunc("GET "+webhooksPath, h.Verify)
	mux.HandleFunc("POST "+webhooksPath, h.Receive)
}

func (h *handler) Verify(
	w http.ResponseWriter,
	r *http.Request,
) {
	mode := r.URL.Query().Get("hub.mode")
	token := r.URL.Query().Get("hub.verify_token")
	challenge := r.URL.Query().Get("hub.challenge")

	if mode != "subscribe" || token != h.verifyToken {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(challenge))
}

func (h *handler) Receive(
	w http.ResponseWriter,
	r *http.Request,
) {
	body, err := io.ReadAll(
		http.MaxBytesReader(w, r.Body, maxWebhookBodyBytes),
	)
	if err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if !verifySignature(
		body,
		[]byte(h.appSecret),
		r.Header.Get("X-Hub-Signature-256"),
	) {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}

	events, err := decodeNotification(body)
	if err != nil {
		switch {
		case errors.Is(err, errInvalidNotificationJSON):
			http.Error(w, "invalid JSON", http.StatusBadRequest)
		case errors.Is(err, errNormalizeNotification):
			http.Error(w, "failed to normalize payload", http.StatusBadRequest)
		default:
			http.Error(w, "invalid webhook payload", http.StatusBadRequest)
		}
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), webhookWorkTimeout)
	defer cancel()

	if err := h.publishEvents(ctx, r.Context(), events); err != nil {
		httpx.ServerErrorResponse(w, r, err)
		return
	}

	w.WriteHeader(http.StatusOK)
}
