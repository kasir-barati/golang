package chat_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/kasir-barati/golang/internal/chat"
)

func TestService(t *testing.T) {
	t.Run("should not call the LLM for an unknown chat", func(t *testing.T) {
		llm := &stubLLM{}
		service := chat.NewService(&memoryChats{}, llm, time.Second)

		_, _, err := service.Send(t.Context(), bson.NewObjectID(), "hi")

		assert.ErrorIs(t, err, chat.ErrNotFound)
		assert.Zero(t, llm.calls)
	})

	t.Run("should keep the cause of an LLM failure", func(t *testing.T) {
		chats := &memoryChats{}
		service := chat.NewService(
			chats,
			&stubLLM{err: errBoom},
			time.Second,
		)

		_, _, err := service.Send(t.Context(), bson.NilObjectID, "hi")

		assert.ErrorIs(t, err, chat.ErrLLM)
		assert.ErrorIs(t, err, errBoom)
		assert.Empty(t, chats.chats)
	})

	t.Run("should give up on a slow LLM", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			chats := &memoryChats{}
			service := chat.NewService(chats, hangingLLM{}, time.Second)
			start := time.Now()

			_, _, err := service.Send(t.Context(), bson.NilObjectID, "hi")

			assert.ErrorIs(t, err, chat.ErrLLM)
			assert.ErrorIs(t, err, context.DeadlineExceeded)
			assert.Equal(t, time.Second, time.Since(start))
			assert.Empty(t, chats.chats)
		})
	})
}

type hangingLLM struct{}

func (hangingLLM) Reply(ctx context.Context, _ string) (string, error) {
	<-ctx.Done()

	return "", ctx.Err()
}
