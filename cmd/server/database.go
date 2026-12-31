package main

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.uber.org/fx"

	"github.com/kasir-barati/golang/internal/chat"
	"github.com/kasir-barati/golang/internal/config"
	"github.com/kasir-barati/golang/internal/handlers"
	"github.com/kasir-barati/golang/internal/llm"
)

const databaseName = "chat"

// DatabaseProvider creates the MongoDB client. It does not wait for the server, so the service starts while MongoDB is unreachable.
func DatabaseProvider(
	lc fx.Lifecycle,
	cfg *config.Config,
) (*mongo.Database, error) {
	client, err := mongo.Connect(
		options.Client().
			ApplyURI(cfg.MongoDB.URI).
			// Bounds every operation whose context has no deadline of its own.
			SetTimeout(cfg.MongoDB.Timeout),
	)
	if err != nil {
		return nil, fmt.Errorf("connect to MongoDB: %w", err)
	}
	lc.Append(fx.StopHook(client.Disconnect))

	return client.Database(databaseName), nil
}

func ChatRepositoryProvider(db *mongo.Database) chat.Repository {
	return chat.NewRepository(db)
}

// ReadinessProvider makes the service ready only while it can write to MongoDB.
func ReadinessProvider(db *mongo.Database, cfg *config.Config) handlers.Check {
	return func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, cfg.MongoDB.Timeout)
		defer cancel()

		return db.Client().Ping(ctx, readpref.Primary())
	}
}

func ChatServiceProvider(
	chats chat.Repository,
	model chat.LLM,
	cfg *config.Config,
) *chat.Service {
	return chat.NewService(chats, model, cfg.LLM.Timeout)
}

func LLMProvider(cfg *config.Config) chat.LLM {
	return llm.NewFaker(cfg.LLM.MaxLatency, cfg.LLM.FailureRate)
}
