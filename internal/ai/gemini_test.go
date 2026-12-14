package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/helalha7/whatsapp-middleware/internal/business"
	"github.com/helalha7/whatsapp-middleware/internal/message"
	"google.golang.org/genai"
)

type profileLookup func(context.Context, int64) (*business.Profile, error)

func (lookup profileLookup) Get(ctx context.Context, tenantID int64) (*business.Profile, error) {
	return lookup(ctx, tenantID)
}

func TestGeminiBusinessInformationCall(t *testing.T) {
	const (
		tenantID = int64(4294967301)
		question = "What about Saturday?"
		policy   = "Walk-ins are welcome when a chair is available."
	)
	history := []message.Message{
		{Direction: message.DirectionInbound, Content: "Do you take walk-ins?"},
		{Direction: message.DirectionOutbound, Content: policy},
		{Direction: message.DirectionInbound, Content: "When is it busiest?"},
		{Direction: message.DirectionInbound, Content: question},
	}
	wantHistory := []*genai.Content{
		genai.NewContentFromText("Do you take walk-ins?", genai.RoleUser),
		genai.NewContentFromText(policy, genai.RoleModel),
		genai.NewContentFromParts([]*genai.Part{
			genai.NewPartFromText("When is it busiest?"),
			genai.NewPartFromText(question),
		}, genai.RoleUser),
	}
	tests := []struct {
		name string
		args string
	}{
		{name: "business profile comes from resolved tenant", args: `{}`},
		{name: "model may not supply another tenant", args: `{"tenant_id":5}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request struct {
					Contents   []*genai.Content  `json:"contents"`
					ToolConfig *genai.ToolConfig `json:"toolConfig"`
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
					http.Error(w, "invalid JSON", http.StatusBadRequest)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if len(request.Contents) < len(wantHistory) || !reflect.DeepEqual(request.Contents[:len(wantHistory)], wantHistory) {
					t.Error("Gemini should receive the session history in order with customer and assistant roles")
					http.Error(w, "invalid history", http.StatusBadRequest)
					return
				}
				mode := request.ToolConfig.FunctionCallingConfig.Mode
				switch len(request.Contents) - len(wantHistory) {
				case 0:
					if mode != genai.FunctionCallingConfigModeAny {
						t.Error("first Gemini request should require a tool call")
					}
					io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"thoughtSignature":"c2ln","functionCall":{"id":"call-1","name":"get_business_information","args":`+tt.args+`}}]},"finishReason":"STOP"}]}`)
				case 2:
					call := request.Contents[len(wantHistory)].Parts[0]
					result := request.Contents[len(wantHistory)+1].Parts[0].FunctionResponse
					if mode != genai.FunctionCallingConfigModeNone || string(call.ThoughtSignature) != "sig" || result.ID != "call-1" {
						t.Error("second Gemini request should preserve the tool call and disable further calls")
					}
					output, ok := result.Response["output"].(map[string]any)
					if !ok || output["name"] != "Nar Barber" || output["walk_in_policy"] != policy {
						t.Errorf("wrong profile returned to Gemini: %v", result.Response)
					}
					if _, ok := output["tenant_id"]; ok {
						t.Error("internal tenant ID sent to Gemini")
					}
					io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"`+policy+`"}]},"finishReason":"STOP"}]}`)
				default:
					t.Errorf("unexpected Gemini request with %d turns", len(request.Contents))
					http.Error(w, "invalid content", http.StatusBadRequest)
				}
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
			var lookedUp bool
			gemini := &Gemini{
				client: &GeminiClient{models: client.Models, model: defaultModel},
				profiles: profileLookup(func(_ context.Context, id int64) (*business.Profile, error) {
					lookedUp = true
					if id != tenantID {
						t.Fatalf("looked up tenant %d, want %d", id, tenantID)
					}
					return &business.Profile{TenantID: id, Name: "Nar Barber", WalkInPolicy: new(policy)}, nil
				}),
			}

			reply, err := gemini.Reply(t.Context(), tenantID, history)
			if tt.args != `{}` {
				if err == nil || lookedUp {
					t.Fatalf("unexpected lookup or success for tool call with arguments: lookup=%t err=%v", lookedUp, err)
				}
				return
			}
			if err != nil || reply != policy || !lookedUp {
				t.Fatalf("reply=%q err=%v lookup=%t", reply, err, lookedUp)
			}
		})
	}
}
