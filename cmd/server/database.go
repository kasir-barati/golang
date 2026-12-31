package main

import (
	"fmt"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.uber.org/fx"

	"github.com/kasir-barati/golang/internal/chat"
	"github.com/kasir-barati/golang/internal/config"
	"github.com/kasir-barati/golang/internal/llm"
)

const databaseName = "chat"

// DatabaseProvider creates the MongoDB client. It does not wait for the server, so the service starts while MongoDB is unreachable.
func DatabaseProvider(
	lc fx.Lifecycle,
	cfg *config.Config,
) (*mongo.Database, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(cfg.MongoDB.URI))
	if err != nil {
		return nil, fmt.Errorf("connect to MongoDB: %w", err)
	}
	lc.Append(fx.StopHook(client.Disconnect))

	return client.Database(databaseName), nil
}

func ChatRepositoryProvider(db *mongo.Database) chat.Repository {
	return chat.NewRepository(db)
}

func LLMProvider(cfg *config.Config) chat.LLM {
	return llm.NewFaker(cfg.LLM.MaxLatency, cfg.LLM.FailureRate)
}
