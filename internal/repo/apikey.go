package repo

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/nexo-tech/taskdog/internal/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrAPIKeyNotFound = errors.New("api key not found")
	ErrAPIKeyRevoked  = errors.New("api key revoked")
)

type APIKeyRepo struct {
	coll *mongo.Collection
}

func NewAPIKeyRepo(coll *mongo.Collection) *APIKeyRepo {
	return &APIKeyRepo{coll: coll}
}

// EnsureIndexes creates required indexes for api_keys collection
func (r *APIKeyRepo) EnsureIndexes(ctx context.Context) error {
	indexes := []mongo.IndexModel{
		{Keys: bson.D{{Key: "org_id", Value: 1}}},
		{
			Keys:    bson.D{{Key: "token_hash", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
	}
	_, err := r.coll.Indexes().CreateMany(ctx, indexes)
	if err != nil {
		return fmt.Errorf("create api key indexes: %w", err)
	}
	return nil
}

// Create creates a new API key and returns both the key model and the raw token.
// The raw token is only available at creation time; it is NOT stored.
func (r *APIKeyRepo) Create(ctx context.Context, orgID primitive.ObjectID, label string) (*models.APIKey, string, error) {
	// Generate random token (48 bytes = 64 chars base64)
	b := make([]byte, 48)
	if _, err := rand.Read(b); err != nil {
		return nil, "", fmt.Errorf("generate token: %w", err)
	}
	rawToken := base64.URLEncoding.EncodeToString(b)

	// Hash for storage
	hash := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(hash[:])

	key := &models.APIKey{
		ID:        primitive.NewObjectID(),
		OrgID:     orgID,
		Label:     label,
		TokenHash: tokenHash,
		CreatedAt: time.Now(),
	}

	_, err := r.coll.InsertOne(ctx, key)
	if err != nil {
		return nil, "", fmt.Errorf("create api key: %w", err)
	}

	return key, rawToken, nil
}

// FindByToken looks up an API key by its raw token (hashes it first)
func (r *APIKeyRepo) FindByToken(ctx context.Context, rawToken string) (*models.APIKey, error) {
	hash := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(hash[:])

	var key models.APIKey
	err := r.coll.FindOne(ctx, bson.M{"token_hash": tokenHash}).Decode(&key)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrAPIKeyNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find api key: %w", err)
	}

	if key.IsRevoked() {
		return nil, ErrAPIKeyRevoked
	}

	// Update last used time (fire and forget)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		r.coll.UpdateOne(ctx, bson.M{"_id": key.ID}, bson.M{"$set": bson.M{"last_used_at": time.Now()}})
	}()

	return &key, nil
}

// ListByOrg returns all API keys for an org (including revoked)
func (r *APIKeyRepo) ListByOrg(ctx context.Context, orgID primitive.ObjectID) ([]*models.APIKey, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cursor, err := r.coll.Find(ctx, bson.M{"org_id": orgID}, opts)
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	defer cursor.Close(ctx)

	var keys []*models.APIKey
	if err := cursor.All(ctx, &keys); err != nil {
		return nil, fmt.Errorf("decode api keys: %w", err)
	}
	return keys, nil
}

// Revoke marks an API key as revoked
func (r *APIKeyRepo) Revoke(ctx context.Context, id primitive.ObjectID) error {
	now := time.Now()
	result, err := r.coll.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"revoked_at": now}})
	if err != nil {
		return fmt.Errorf("revoke api key: %w", err)
	}
	if result.MatchedCount == 0 {
		return ErrAPIKeyNotFound
	}
	return nil
}

// Delete permanently removes an API key
func (r *APIKeyRepo) Delete(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.coll.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return fmt.Errorf("delete api key: %w", err)
	}
	if result.DeletedCount == 0 {
		return ErrAPIKeyNotFound
	}
	return nil
}
