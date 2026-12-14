package classifier

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/helalha7/whatsapp-middleware/internal/message"
)

type structuredGenerator interface {
	GenerateJSON(ctx context.Context, history []message.Message, instruction string, schema map[string]any) ([]byte, error)
}

type Classifier struct {
	generator structuredGenerator
}

func New(generator structuredGenerator) *Classifier {
	return &Classifier{generator: generator}
}

// Reply returns the raw intent for the WhatsApp intent preview.
func (c *Classifier) Reply(ctx context.Context, _ int64, history []message.Message) (string, error) {
	intent, err := c.Classify(ctx, history)
	return string(intent), err
}

// Classify returns the intent of the latest customer message.
func (c *Classifier) Classify(ctx context.Context, history []message.Message) (Intent, error) {
	response, err := c.generator.GenerateJSON(ctx, history, instruction, map[string]any{
		"type": "object",
		"properties": map[string]any{
			"intent": map[string]any{"type": "string", "enum": intents},
		},
		"required":             []string{"intent"},
		"additionalProperties": false,
	})
	if err != nil {
		return "", err
	}

	var result map[string]json.RawMessage
	if err := json.Unmarshal(response, &result); err != nil || len(result) != 1 {
		return "", errors.New("invalid intent classification response")
	}
	var intent Intent
	if err := json.Unmarshal(result["intent"], &intent); err != nil || !slices.Contains(intents, intent) {
		return "", errors.New("intent classification response must contain a supported intent")
	}
	return intent, nil
}
