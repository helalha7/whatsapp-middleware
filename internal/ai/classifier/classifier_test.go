package classifier

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/helalha7/whatsapp-middleware/internal/message"
)

type generatorFunc func(context.Context, []message.Message, string, map[string]any) ([]byte, error)

func (f generatorFunc) GenerateJSON(ctx context.Context, history []message.Message, prompt string, schema map[string]any) ([]byte, error) {
	return f(ctx, history, prompt, schema)
}

func TestClassifyUsesSessionAndIntentSchema(t *testing.T) {
	history := []message.Message{
		{Direction: message.DirectionInbound, Content: "Can I book a haircut tomorrow?"},
		{Direction: message.DirectionOutbound, Content: "Which day would work for you?"},
		{Direction: message.DirectionInbound, Content: "What about Friday?"},
	}
	generator := generatorFunc(func(_ context.Context, got []message.Message, prompt string, schema map[string]any) ([]byte, error) {
		if !reflect.DeepEqual(got, history) || prompt == "" {
			t.Fatal("expected the conversation history and classification prompt")
		}
		want := map[string]any{
			"type": "object",
			"properties": map[string]any{
				"intent": map[string]any{"type": "string", "enum": []Intent{
					"business_question", "appointment", "human_support", "greeting", "unsupported_request",
				}},
			},
			"required":             []string{"intent"},
			"additionalProperties": false,
		}
		if !reflect.DeepEqual(schema, want) {
			t.Fatalf("unexpected intent schema: %v", schema)
		}
		return []byte(`{"intent":"appointment"}`), nil
	})
	got, err := New(generator).Classify(t.Context(), history)
	if err != nil || got != Appointment {
		t.Fatalf("got %q, %v; want appointment", got, err)
	}
}

func TestClassifyRejectsInvalidOutput(t *testing.T) {
	for _, output := range []string{
		``, `appointment`, `{}`, `{"intent":null}`, `{"intent":[]}`,
		`{"intent":"ticket"}`, `{"intent":"greeting","action":"create_ticket"}`,
		`{"intent":"greeting"} {"intent":"appointment"}`,
	} {
		t.Run(output, func(t *testing.T) {
			generator := generatorFunc(func(context.Context, []message.Message, string, map[string]any) ([]byte, error) {
				return []byte(output), nil
			})
			history := []message.Message{{Direction: message.DirectionInbound, Content: "Hello"}}
			if intent, err := New(generator).Classify(t.Context(), history); err == nil || intent != "" {
				t.Fatalf("invalid output returned intent %q, err %v", intent, err)
			}
		})
	}
}

func TestClassifyPropagatesProviderError(t *testing.T) {
	unavailable := errors.New("provider unavailable")
	generator := generatorFunc(func(context.Context, []message.Message, string, map[string]any) ([]byte, error) {
		return nil, unavailable
	})
	history := []message.Message{{Direction: message.DirectionInbound, Content: "Hello"}}
	if intent, err := New(generator).Classify(t.Context(), history); !errors.Is(err, unavailable) || intent != "" {
		t.Fatalf("provider failure returned intent %q, err %v", intent, err)
	}
}

func TestReplyReturnsRawIntent(t *testing.T) {
	generator := generatorFunc(func(context.Context, []message.Message, string, map[string]any) ([]byte, error) {
		return []byte(`{"intent":"human_support"}`), nil
	})
	history := []message.Message{{Direction: message.DirectionInbound, Content: "I was charged twice."}}
	reply, err := New(generator).Reply(t.Context(), 4, history)
	if err != nil || reply != "human_support" {
		t.Fatalf("got %q, %v; want human_support", reply, err)
	}
}
