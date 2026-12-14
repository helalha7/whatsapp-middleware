package ai

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/helalha7/whatsapp-middleware/internal/message"
	"google.golang.org/genai"
)

func TestGeminiClientGenerateJSON(t *testing.T) {
	const response = `{"intent":"human_support"}`
	schema := map[string]any{"type": "object"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Contents          []*genai.Content `json:"contents"`
			SystemInstruction *genai.Content   `json:"systemInstruction"`
			GenerationConfig  struct {
				ResponseMIMEType   string         `json:"responseMimeType"`
				ResponseJSONSchema map[string]any `json:"responseJsonSchema"`
			} `json:"generationConfig"`
			Tools []json.RawMessage `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		wantHistory := []*genai.Content{
			genai.NewContentFromText("I need help.", genai.RoleUser),
			genai.NewContentFromText("What happened?", genai.RoleModel),
			genai.NewContentFromText("I was charged twice.", genai.RoleUser),
		}
		if !reflect.DeepEqual(request.Contents, wantHistory) || request.SystemInstruction == nil ||
			len(request.SystemInstruction.Parts) != 1 || request.SystemInstruction.Parts[0].Text != "Classify this message." {
			t.Error("expected the supplied instruction and conversation history")
		}
		if request.GenerationConfig.ResponseMIMEType != "application/json" ||
			!reflect.DeepEqual(request.GenerationConfig.ResponseJSONSchema, schema) || len(request.Tools) != 0 {
			t.Error("expected a structured JSON response request without tools")
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"{\"intent\":\"human_support\"}"}]},"finishReason":"STOP"}]}`)
	}))
	defer server.Close()

	client, err := genai.NewClient(t.Context(), &genai.ClientConfig{
		APIKey:      "test-key",
		Backend:     genai.BackendGeminiAPI,
		HTTPOptions: genai.HTTPOptions{BaseURL: server.URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	gemini := &GeminiClient{models: client.Models, model: defaultModel}
	history := []message.Message{
		{Direction: message.DirectionInbound, Content: "I need help."},
		{Direction: message.DirectionOutbound, Content: "What happened?"},
		{Direction: message.DirectionInbound, Content: "I was charged twice."},
	}
	got, err := gemini.GenerateJSON(t.Context(), history, "Classify this message.", schema)
	if err != nil || string(got) != response {
		t.Fatalf("response=%q err=%v", got, err)
	}
}
