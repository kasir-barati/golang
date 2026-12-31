// Package chat is the chat feature: its documents, storage and endpoints.
package chat

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Values of Message.Role.
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// Chat is a document of the chats collection.
type Chat struct {
	// ID is returned by the API as chatId.
	ID bson.ObjectID `bson:"_id"`
	// CreatedAt is when the chat started (UTC).
	CreatedAt time.Time `bson:"createdAt"`
	// Messages are the messages and replies, oldest first.
	Messages []Message `bson:"messages"`
}

// Message is one message or reply of a chat.
type Message struct {
	// Role is user or assistant.
	Role string `bson:"role"`
	// Content is the message or reply text.
	Content string `bson:"content"`
	// CreatedAt is when the message was created (UTC).
	CreatedAt time.Time `bson:"createdAt"`
}
