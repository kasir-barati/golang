package chat

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/kasir-barati/golang/internal/logging"
)

type SendMessageInput struct {
	Body struct {
		ChatID  string `json:"chatId,omitempty" pattern:"^[0-9a-f]{24}$" doc:"Send chatId along with the next message to continue that chat; omit to start one"`
		Message string `json:"message" minLength:"1" maxLength:"10000"`
	}
}

type SendMessageOutput struct {
	Body struct {
		ChatID string `json:"chatId"`
		Reply  string `json:"reply"`
	}
}

type ListChatsInput struct {
	Cursor string `query:"cursor" pattern:"^[0-9a-f]{24}$" doc:"nextCursor of the previous page"`
	Limit  int    `query:"limit"                                                                 minimum:"1" maximum:"100" default:"20"`
}

type ChatSummary struct {
	ChatID    string    `json:"chatId"`
	CreatedAt time.Time `json:"createdAt"`
}

type ListChatsOutput struct {
	Body struct {
		Chats      []ChatSummary `json:"chats" nullable:"false"`
		NextCursor string        `json:"nextCursor,omitempty" doc:"Absent on the last page"`
	}
}

type handler struct {
	service *Service
	logger  *slog.Logger
}

// RegisterRoutes adds the chat endpoints.
func RegisterRoutes(
	api huma.API,
	service *Service,
	logger *slog.Logger,
) {
	h := &handler{service: service, logger: logger}

	huma.Register(api, huma.Operation{
		OperationID: "send-message",
		Method:      http.MethodPost,
		Path:        "/api/v1/chats",
		Summary:     "Send a message and get the reply",
		Errors: []int{
			http.StatusNotFound,
			http.StatusRequestEntityTooLarge,
			http.StatusBadGateway,
			http.StatusGatewayTimeout,
			http.StatusServiceUnavailable,
			http.StatusInternalServerError,
		},
	}, h.send)
	sent := api.OpenAPI().Paths["/api/v1/chats"].Post.Responses
	sent["404"].Description = "No chat has this chatId"
	sent["413"].Description = "The chat is full; the message is not stored"
	sent["500"].Description = "The chat could not be accessed"
	sent["502"].Description = "The language model failed; nothing is stored"
	sent["503"].Description = "The database timed out, or too many requests are in flight"
	sent["504"].Description = "The language model did not answer in time; nothing is stored"

	huma.Register(api, huma.Operation{
		OperationID: "list-chats",
		Method:      http.MethodGet,
		Path:        "/api/v1/chats",
		Summary:     "List chats, newest first",
		Errors: []int{
			http.StatusServiceUnavailable,
			http.StatusInternalServerError,
		},
	}, h.list)
	listed := api.OpenAPI().Paths["/api/v1/chats"].Get.Responses
	listed["500"].Description = "The chats could not be accessed"
	listed["503"].Description = "The database timed out, or too many requests are in flight"
}

func (h *handler) send(
	ctx context.Context,
	input *SendMessageInput,
) (*SendMessageOutput, error) {
	id, err := parseID(input.Body.ChatID, "chatId")
	if err != nil {
		return nil, err
	}

	id, reply, err := h.service.Send(ctx, id, input.Body.Message)
	if err != nil {
		return nil, h.httpError(ctx, err)
	}

	output := &SendMessageOutput{}
	output.Body.ChatID = id.Hex()
	output.Body.Reply = reply

	return output, nil
}

func (h *handler) list(
	ctx context.Context,
	input *ListChatsInput,
) (*ListChatsOutput, error) {
	before, err := parseID(input.Cursor, "cursor")
	if err != nil {
		return nil, err
	}

	chats, next, err := h.service.List(ctx, before, input.Limit)
	if err != nil {
		return nil, h.httpError(ctx, err)
	}

	output := &ListChatsOutput{}
	if !next.IsZero() {
		output.Body.NextCursor = next.Hex()
	}

	output.Body.Chats = make([]ChatSummary, 0, len(chats))
	for _, chat := range chats {
		output.Body.Chats = append(output.Body.Chats, ChatSummary{
			ChatID:    chat.ID.Hex(),
			CreatedAt: chat.CreatedAt,
		})
	}

	return output, nil
}

// parseID reads an optional ID; an empty value is the zero ID.
func parseID(value, field string) (bson.ObjectID, error) {
	if value == "" {
		return bson.NilObjectID, nil
	}

	id, err := bson.ObjectIDFromHex(value)
	if err != nil {
		return id, huma.Error422UnprocessableEntity("invalid " + field)
	}

	return id, nil
}

// httpError maps err to a response that hides its details from the caller.
func (h *handler) httpError(ctx context.Context, err error) error {
	if errors.Is(err, ErrNotFound) {
		return huma.Error404NotFound("chat not found")
	}
	if errors.Is(err, ErrFull) {
		return huma.NewError(
			http.StatusRequestEntityTooLarge,
			"the chat cannot grow any more",
		)
	}
	if errors.Is(err, ErrLLM) {
		h.logger.ErrorContext(
			ctx,
			"LLM call failed",
			slog.Any(logging.KeyError, err),
		)

		if errors.Is(err, context.DeadlineExceeded) {
			return huma.Error504GatewayTimeout("the language model timed out")
		}

		return huma.Error502BadGateway("the language model failed")
	}
	h.logger.ErrorContext(
		ctx,
		"Database call failed",
		slog.Any(logging.KeyError, err),
	)

	if mongo.IsTimeout(err) {
		return huma.Error503ServiceUnavailable("the database timed out")
	}

	return huma.Error500InternalServerError("the chat could not be accessed")
}
