package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/helalha7/whatsapp-middleware/internal/message"
	"google.golang.org/genai"
)

const defaultModel = "gemini-3.5-flash-lite"

type GeminiClient struct {
	models *genai.Models
	model  string
}

func NewGeminiClient(ctx context.Context, apiKey, model string) (*GeminiClient, error) {
	if model == "" {
		model = defaultModel
	}
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return nil, errors.New("initialize Gemini client")
	}
	return &GeminiClient{models: client.Models, model: model}, nil
}

// GenerateJSON requests structured output for the supplied conversation, without tools.
func (g *GeminiClient) GenerateJSON(ctx context.Context, history []message.Message, instruction string, schema map[string]any) ([]byte, error) {
	contents, err := conversationContents(history)
	if err != nil {
		return nil, err
	}
	response, err := g.generate(ctx, contents, &genai.GenerateContentConfig{
		SystemInstruction:  genai.NewContentFromText(instruction, genai.RoleUser),
		ResponseMIMEType:   "application/json",
		ResponseJsonSchema: schema,
		MaxOutputTokens:    1024,
	})
	if err != nil {
		return nil, err
	}
	if len(response.Candidates) == 0 || response.Candidates[0] == nil ||
		response.Candidates[0].FinishReason != genai.FinishReasonStop {
		return nil, errors.New("Gemini did not finish the structured response")
	}
	text := strings.TrimSpace(response.Text())
	if text == "" {
		return nil, errors.New("Gemini returned an empty structured response")
	}
	return []byte(text), nil
}

func (g *GeminiClient) generate(ctx context.Context, contents []*genai.Content, config *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error) {
	response, err := g.models.GenerateContent(ctx, g.model, contents, config)
	if err == nil {
		return response, nil
	}
	// The provider's error body can contain request content.
	var apiErr genai.APIError
	switch {
	case ctx.Err() != nil:
		return nil, fmt.Errorf("generate Gemini content: %w", ctx.Err())
	case errors.As(err, &apiErr):
		return nil, fmt.Errorf("Gemini API returned HTTP %d", apiErr.Code)
	default:
		return nil, errors.New("Gemini request failed")
	}
}
