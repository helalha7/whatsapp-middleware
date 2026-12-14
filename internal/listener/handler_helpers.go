package listener

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/helalha7/whatsapp-middleware/internal/event"
)

var (
	errInvalidNotificationJSON    = errors.New("invalid notification JSON")
	errInvalidNotificationPayload = errors.New("invalid notification payload")
	errNormalizeNotification      = errors.New("normalize notification")
)

func decodeNotification(body []byte) ([]event.InboundMessage, error) {
	var payload payload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("%w: %v", errInvalidNotificationJSON, err)
	}
	if err := validatePayload(payload); err != nil {
		return nil, fmt.Errorf("%w: %v", errInvalidNotificationPayload, err)
	}

	events, err := normalizePayload(payload)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errNormalizeNotification, err)
	}
	return events, nil
}

func (h *handler) publishEvents(
	ctx context.Context,
	releaseBaseCtx context.Context,
	events []event.InboundMessage,
) error {
	for _, event := range events {
		isNew, err := h.messageRegistry.RegisterInboundMessage(
			ctx,
			event.BusinessAccountID,
			event.WhatsAppMessageID,
		)
		if err != nil {
			return err
		}
		if !isNew {
			continue
		}

		if err := h.inboundPublisher.Publish(ctx, event); err != nil {
			releaseCtx, releaseCancel := context.WithTimeout(
				context.WithoutCancel(releaseBaseCtx),
				webhookWorkTimeout,
			)
			releaseErr := h.messageRegistry.ReleaseInboundMessage(
				releaseCtx,
				event.BusinessAccountID,
				event.WhatsAppMessageID,
			)
			releaseCancel()

			return errors.Join(err, releaseErr)
		}
	}

	return nil
}

func validatePayload(
	p payload,
) error {
	if p.Object != "whatsapp_business_account" {
		return fmt.Errorf("unexpected webhook object %q", p.Object)
	}
	if len(p.Entry) == 0 {
		return errors.New("webhook payload contains no entries")
	}

	return nil
}

func verifySignature(
	body []byte,
	secret []byte,
	signature string,
) bool {
	signature, found := strings.CutPrefix(signature, "sha256=")
	if !found {
		return false
	}

	received, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}

	mac := hmac.New(sha256.New, secret)
	mac.Write(body)

	expected := mac.Sum(nil)

	return hmac.Equal(expected, received)
}
