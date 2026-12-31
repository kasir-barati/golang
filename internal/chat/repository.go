package chat

import (
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	chatsCollection = "chats"
	fieldID         = "_id"
	fieldMessages   = "messages"

	// codeDocumentTooLarge is MongoDB's BSONObjectTooLarge.
	codeDocumentTooLarge = 10334
)

var (
	// ErrNotFound means no chat has the given ID.
	ErrNotFound = errors.New("chat not found")
	// ErrFull means the chat has reached MongoDB's size limit for a document.
	ErrFull = errors.New("chat is full")
)

// MongoRepository is the Repository on MongoDB. It is the only writer of the
// chats collection, and it only inserts chats and pushes messages. The default
// _id index serves every query.
type MongoRepository struct {
	collection *mongo.Collection
}

// NewRepository returns a repository on the chats collection of db.
func NewRepository(db *mongo.Database) *MongoRepository {
	return &MongoRepository{collection: db.Collection(chatsCollection)}
}

// Exists returns ErrNotFound when there is no chat with id.
func (r *MongoRepository) Exists(ctx context.Context, id bson.ObjectID) error {
	err := r.collection.FindOne(
		ctx,
		bson.M{fieldID: id},
		options.FindOne().SetProjection(bson.M{fieldID: 1}),
	).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("find chat: %w", err)
	}

	return nil
}

// Create inserts chat in one operation.
func (r *MongoRepository) Create(ctx context.Context, chat Chat) error {
	if _, err := r.collection.InsertOne(ctx, chat); err != nil {
		return fmt.Errorf("insert chat: %w", err)
	}

	return nil
}

// Append adds messages to the end of a chat in one operation.
func (r *MongoRepository) Append(
	ctx context.Context,
	id bson.ObjectID,
	messages ...Message,
) error {
	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{fieldID: id},
		bson.M{"$push": bson.M{fieldMessages: bson.M{"$each": messages}}},
	)
	var serverErr mongo.ServerError
	if errors.As(err, &serverErr) &&
		serverErr.HasErrorCode(codeDocumentTooLarge) {
		return fmt.Errorf("push messages: %w: %w", ErrFull, err)
	}
	if err != nil {
		return fmt.Errorf("push messages: %w", err)
	}
	if result.MatchedCount == 0 {
		return ErrNotFound
	}

	return nil
}

// List returns up to limit chats without their messages, newest first.
// A non-zero before returns only chats older than that ID.
func (r *MongoRepository) List(
	ctx context.Context,
	before bson.ObjectID,
	limit int,
) ([]Chat, error) {
	filter := bson.M{}
	if !before.IsZero() {
		filter[fieldID] = bson.M{"$lt": before}
	}

	cursor, err := r.collection.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.M{fieldID: -1}).
			SetLimit(int64(limit)).
			SetProjection(bson.M{fieldMessages: 0}),
	)
	if err != nil {
		return nil, fmt.Errorf("find chats: %w", err)
	}

	var chats []Chat
	if err := cursor.All(ctx, &chats); err != nil {
		return nil, fmt.Errorf("decode chats: %w", err)
	}

	return chats, nil
}
