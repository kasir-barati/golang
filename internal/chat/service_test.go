package chat_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/kasir-barati/golang/internal/chat"
)

func TestService(t *testing.T) {
	t.Run("should not call the LLM for an unknown chat", func(t *testing.T) {
		llm := &stubLLM{}
		service := chat.NewService(&memoryChats{}, llm)

		_, _, err := service.Send(t.Context(), bson.NewObjectID(), "hi")

		assert.ErrorIs(t, err, chat.ErrNotFound)
		assert.Zero(t, llm.calls)
	})

	t.Run("should keep the cause of an LLM failure", func(t *testing.T) {
		chats := &memoryChats{}
		service := chat.NewService(chats, &stubLLM{err: errBoom})

		_, _, err := service.Send(t.Context(), bson.NilObjectID, "hi")

		assert.ErrorIs(t, err, chat.ErrLLM)
		assert.ErrorIs(t, err, errBoom)
		assert.Empty(t, chats.chats)
	})
}
