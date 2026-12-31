package chat

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ErrLLM means the language model did not answer.
var ErrLLM = errors.New("llm call failed")

// Repository stores chats.
type Repository interface {
	Exists(ctx context.Context, id bson.ObjectID) error
	Create(ctx context.Context, chat Chat) error
	Append(
		ctx context.Context,
		id bson.ObjectID,
		messages ...Message,
	) error
	List(
		ctx context.Context,
		before bson.ObjectID,
		limit int,
	) ([]Chat, error)
}

// LLM answers messages.
type LLM interface {
	Reply(ctx context.Context, message string) (string, error)
}

// Service is the logic of the chat feature, independent of HTTP.
type Service struct {
	chats Repository
	llm   LLM
	// llmTimeout is the longest to wait for a reply. The database client has
	// its own timeout.
	llmTimeout time.Duration
}

// NewService returns a Service on chats and llm.
func NewService(
	chats Repository,
	llm LLM,
	llmTimeout time.Duration,
) *Service {
	return &Service{chats: chats, llm: llm, llmTimeout: llmTimeout}
}

func (s *Service) reply(ctx context.Context, content string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, s.llmTimeout)
	defer cancel()

	reply, err := s.llm.Reply(ctx, content)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrLLM, err)
	}

	return reply, nil
}

// now is the current time as MongoDB stores it.
func now() time.Time {
	return time.Now().UTC().Truncate(time.Millisecond)
}

// Send adds content to the chat with id, or to a new chat when id is zero, and
// returns the chat's ID and the reply. It calls the LLM before writing, so a
// failed call leaves no half chat.
func (s *Service) Send(
	ctx context.Context,
	id bson.ObjectID,
	content string,
) (bson.ObjectID, string, error) {
	question := Message{Role: RoleUser, Content: content, CreatedAt: now()}

	if !id.IsZero() {
		if err := s.chats.Exists(ctx, id); err != nil {
			return id, "", err
		}
	}

	reply, err := s.reply(ctx, content)
	if err != nil {
		return id, "", err
	}

	id, err = s.save(ctx, id, question, Message{
		Role:      RoleAssistant,
		Content:   reply,
		CreatedAt: now(),
	})

	return id, reply, err
}

// save writes both messages at once, to a new chat when id is zero.
func (s *Service) save(
	ctx context.Context,
	id bson.ObjectID,
	messages ...Message,
) (bson.ObjectID, error) {
	if !id.IsZero() {
		return id, s.chats.Append(ctx, id, messages...)
	}

	chat := Chat{
		ID:        bson.NewObjectID(),
		CreatedAt: messages[0].CreatedAt,
		Messages:  messages,
	}

	return chat.ID, s.chats.Create(ctx, chat)
}

// List returns a page of up to limit chats, newest first, older than before
// unless it is zero. next is the before of the following page, zero on the last.
func (s *Service) List(
	ctx context.Context,
	before bson.ObjectID,
	limit int,
) (chats []Chat, next bson.ObjectID, err error) {
	// One more than asked tells whether there is a next page.
	chats, err = s.chats.List(ctx, before, limit+1)
	if err != nil || len(chats) <= limit {
		return chats, next, err
	}

	chats = chats[:limit]

	return chats, chats[limit-1].ID, nil
}
