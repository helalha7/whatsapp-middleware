package ai

import (
	"errors"

	"github.com/helalha7/whatsapp-middleware/internal/message"
	"google.golang.org/genai"
)

func conversationContents(history []message.Message) ([]*genai.Content, error) {
	if len(history) == 0 || history[len(history)-1].Direction != message.DirectionInbound {
		return nil, errors.New("AI conversation history must end with a customer message")
	}

	contents := make([]*genai.Content, 0, len(history))
	for _, msg := range history {
		var role genai.Role
		switch msg.Direction {
		case message.DirectionInbound:
			role = genai.RoleUser
		case message.DirectionOutbound:
			role = genai.RoleModel
		default:
			return nil, errors.New("unexpected message direction in AI conversation history")
		}

		part := genai.NewPartFromText(msg.Content)
		if last := len(contents) - 1; last >= 0 && contents[last].Role == string(role) {
			contents[last].Parts = append(contents[last].Parts, part)
		} else {
			contents = append(contents, genai.NewContentFromParts([]*genai.Part{part}, role))
		}
	}
	return contents, nil
}
