package db

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Connect establishes a connection to MongoDB and returns the database
func Connect(ctx context.Context, uri, dbName string) (*mongo.Database, error) {
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, fmt.Errorf("connect mongo: %w", err)
	}

	if err := client.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("ping mongo: %w", err)
	}

	return client.Database(dbName), nil
}

// Collections returns collection names used by TaskDog
type Collections struct {
	Tasks       *mongo.Collection
	Groups      *mongo.Collection
	Scratchpads *mongo.Collection
	Snapshots   *mongo.Collection
	Categories  *mongo.Collection
	Orgs        *mongo.Collection
	Users       *mongo.Collection
	Sessions    *mongo.Collection
	APIKeys     *mongo.Collection
}

// NewCollections creates collection references for all TaskDog entities
func NewCollections(db *mongo.Database) *Collections {
	return &Collections{
		Tasks:       db.Collection("tasks"),
		Groups:      db.Collection("groups"),
		Scratchpads: db.Collection("scratchpads"),
		Snapshots:   db.Collection("snapshots"),
		Categories:  db.Collection("categories"),
		Orgs:        db.Collection("orgs"),
		Users:       db.Collection("users"),
		Sessions:    db.Collection("sessions"),
		APIKeys:     db.Collection("api_keys"),
	}
}
