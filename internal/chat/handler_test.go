package chat_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kasir-barati/golang/internal/chat"

	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
)

var errBoom = errors.New("boom")

// memoryChats keeps chats in the order they were created.
type memoryChats struct {
	chats []chat.Chat
	err   error
}

func (m *memoryChats) find(id bson.ObjectID) int {
	for i, created := range m.chats {
		if created.ID == id {
			return i
		}
	}

	return -1
}

func (m *memoryChats) Exists(_ context.Context, id bson.ObjectID) error {
	if m.find(id) < 0 {
		return chat.ErrNotFound
	}

	return m.err
}

func (m *memoryChats) Create(_ context.Context, created chat.Chat) error {
	if m.err != nil {
		return m.err
	}
	m.chats = append(m.chats, created)

	return nil
}

func (m *memoryChats) Append(
	_ context.Context,
	id bson.ObjectID,
	messages ...chat.Message,
) error {
	i := m.find(id)
	m.chats[i].Messages = append(m.chats[i].Messages, messages...)

	return m.err
}

func (m *memoryChats) List(
	_ context.Context,
	before bson.ObjectID,
	limit int,
) ([]chat.Chat, error) {
	end := len(m.chats)
	if !before.IsZero() {
		end = m.find(before)
	}

	var page []chat.Chat
	for i := end - 1; i >= 0 && len(page) < limit; i-- {
		page = append(page, m.chats[i])
	}

	return page, m.err
}

type stubLLM struct {
	err   error
	calls int
}

func (s *stubLLM) Reply(context.Context, string) (string, error) {
	s.calls++

	return "hello", s.err
}

func newAPI(
	t *testing.T,
	chats *memoryChats,
	llm *stubLLM,
) humatest.TestAPI {
	t.Helper()

	_, api := humatest.New(t)
	chat.RegisterRoutes(
		api,
		chat.NewService(chats, llm, time.Second),
		slog.New(slog.DiscardHandler),
	)

	return api
}

func decode(t *testing.T, body []byte) (out struct {
	ChatID     string             `json:"chatId"`
	Reply      string             `json:"reply"`
	Chats      []chat.ChatSummary `json:"chats"`
	NextCursor string             `json:"nextCursor"`
},
) {
	t.Helper()
	require.NoError(t, json.Unmarshal(body, &out))

	return out
}

func TestSendMessage(t *testing.T) {
	t.Run("should start a chat, then continue it", func(t *testing.T) {
		chats := &memoryChats{}
		api := newAPI(t, chats, &stubLLM{})

		started := api.Post("/api/v1/chats", map[string]any{"message": "hi"})
		require.Equal(t, http.StatusOK, started.Code)
		first := decode(t, started.Body.Bytes())
		continued := api.Post("/api/v1/chats", map[string]any{
			"chatId": first.ChatID, "message": "again",
		})

		require.Equal(t, http.StatusOK, continued.Code)
		assert.Equal(t, "hello", first.Reply)
		assert.Equal(t, first.ChatID, decode(t, continued.Body.Bytes()).ChatID)
		require.Len(t, chats.chats, 1)
		got := make([][2]string, 0, 4)
		for _, m := range chats.chats[0].Messages {
			got = append(got, [2]string{m.Role, m.Content})
		}
		assert.Equal(t, [][2]string{
			{chat.RoleUser, "hi"},
			{chat.RoleAssistant, "hello"},
			{chat.RoleUser, "again"},
			{chat.RoleAssistant, "hello"},
		}, got)
	})

	rejected := map[string]struct {
		body   map[string]any
		status int
	}{
		"should reject an unknown chat": {
			map[string]any{"chatId": bson.NewObjectID().Hex(), "message": "x"},
			http.StatusNotFound,
		},
		"should reject a malformed chatId": {
			map[string]any{"chatId": "nope", "message": "x"},
			http.StatusUnprocessableEntity,
		},
		"should reject an empty message": {
			map[string]any{"message": ""},
			http.StatusUnprocessableEntity,
		},
		"should reject a message over 10,000 characters": {
			map[string]any{"message": strings.Repeat("a", 10001)},
			http.StatusUnprocessableEntity,
		},
	}
	for name, tt := range rejected {
		t.Run(name, func(t *testing.T) {
			llm := &stubLLM{}

			res := newAPI(t, &memoryChats{}, llm).Post("/api/v1/chats", tt.body)

			assert.Equal(t, tt.status, res.Code)
			assert.Zero(t, llm.calls)
		})
	}

	t.Run("should save nothing when the LLM fails", func(t *testing.T) {
		chats := &memoryChats{}

		res := newAPI(t, chats, &stubLLM{err: errBoom}).
			Post("/api/v1/chats", map[string]any{"message": "hi"})

		assert.Equal(t, http.StatusBadGateway, res.Code)
		assert.Empty(t, chats.chats)
	})

	t.Run("should answer 413 when the chat is full", func(t *testing.T) {
		chats := &memoryChats{err: chat.ErrFull}

		res := newAPI(t, chats, &stubLLM{}).
			Post("/api/v1/chats", map[string]any{"message": "hi"})

		assert.Equal(t, http.StatusRequestEntityTooLarge, res.Code)
	})

	t.Run("should answer 503 when the database times out", func(t *testing.T) {
		chats := &memoryChats{err: context.DeadlineExceeded}

		res := newAPI(t, chats, &stubLLM{}).
			Post("/api/v1/chats", map[string]any{"message": "hi"})

		assert.Equal(t, http.StatusServiceUnavailable, res.Code)
	})

	t.Run("should hide database errors", func(t *testing.T) {
		res := newAPI(t, &memoryChats{err: errBoom}, &stubLLM{}).
			Post("/api/v1/chats", map[string]any{"message": "hi"})

		assert.Equal(t, http.StatusInternalServerError, res.Code)
		assert.NotContains(t, res.Body.String(), "boom")
	})
}

func TestListChats(t *testing.T) {
	t.Run("should page through chats, newest first", func(t *testing.T) {
		chats := &memoryChats{}
		for range 3 {
			chats.chats = append(
				chats.chats,
				chat.Chat{ID: bson.NewObjectID()},
			)
		}
		api := newAPI(t, chats, &stubLLM{})

		first := decode(t, api.Get("/api/v1/chats?limit=2").Body.Bytes())
		last := decode(t, api.Get(
			"/api/v1/chats?limit=2&cursor="+first.NextCursor,
		).Body.Bytes())

		require.Len(t, first.Chats, 2)
		require.Len(t, last.Chats, 1)
		assert.Equal(t, chats.chats[2].ID.Hex(), first.Chats[0].ChatID)
		assert.Equal(t, chats.chats[0].ID.Hex(), last.Chats[0].ChatID)
		assert.Empty(t, last.NextCursor)
	})

	t.Run("should return an empty list, not null", func(t *testing.T) {
		res := newAPI(t, &memoryChats{}, &stubLLM{}).Get("/api/v1/chats")

		assert.Contains(t, res.Body.String(), `"chats":[]`)
	})

	for name, query := range map[string]string{
		"should reject a malformed cursor": "cursor=nope",
		"should reject a limit over 100":   "limit=101",
	} {
		t.Run(name, func(t *testing.T) {
			res := newAPI(t, &memoryChats{}, &stubLLM{}).
				Get("/api/v1/chats?" + query)

			assert.Equal(t, http.StatusUnprocessableEntity, res.Code)
		})
	}
}
