package repo

import (
	"context"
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
	ErrOrgNotFound = errors.New("org not found")
)

type OrgRepo struct {
	coll *mongo.Collection
}

func NewOrgRepo(coll *mongo.Collection) *OrgRepo {
	return &OrgRepo{coll: coll}
}

// EnsureIndexes creates required indexes for orgs collection
func (r *OrgRepo) EnsureIndexes(ctx context.Context) error {
	indexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "slug", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
	}
	_, err := r.coll.Indexes().CreateMany(ctx, indexes)
	if err != nil {
		return fmt.Errorf("create org indexes: %w", err)
	}
	return nil
}

// FindByID retrieves an org by its ID
func (r *OrgRepo) FindByID(ctx context.Context, id primitive.ObjectID) (*models.Org, error) {
	var org models.Org
	err := r.coll.FindOne(ctx, bson.M{"_id": id}).Decode(&org)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrOrgNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find org %s: %w", id.Hex(), err)
	}
	return &org, nil
}

// FindBySlug retrieves an org by its slug
func (r *OrgRepo) FindBySlug(ctx context.Context, slug string) (*models.Org, error) {
	var org models.Org
	err := r.coll.FindOne(ctx, bson.M{"slug": slug}).Decode(&org)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil // Not found, but not an error
	}
	if err != nil {
		return nil, fmt.Errorf("find org by slug %s: %w", slug, err)
	}
	return &org, nil
}

// GetOrCreateDefault ensures the default org exists and returns it
func (r *OrgRepo) GetOrCreateDefault(ctx context.Context) (*models.Org, error) {
	org, err := r.FindBySlug(ctx, models.DefaultOrgSlug)
	if err != nil {
		return nil, err
	}
	if org != nil {
		return org, nil
	}

	// Create default org
	org = &models.Org{
		ID:        primitive.NewObjectID(),
		Slug:      models.DefaultOrgSlug,
		Name:      "Default",
		CreatedAt: time.Now(),
	}

	_, err = r.coll.InsertOne(ctx, org)
	if mongo.IsDuplicateKeyError(err) {
		// Race condition: another request created it
		return r.FindBySlug(ctx, models.DefaultOrgSlug)
	}
	if err != nil {
		return nil, fmt.Errorf("create default org: %w", err)
	}
	return org, nil
}

// Insert creates a new org
func (r *OrgRepo) Insert(ctx context.Context, org *models.Org) error {
	org.ID = primitive.NewObjectID()
	org.CreatedAt = time.Now()

	_, err := r.coll.InsertOne(ctx, org)
	if err != nil {
		return fmt.Errorf("insert org: %w", err)
	}
	return nil
}
