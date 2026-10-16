package repo

import (
	"context"
	"errors"
	"fmt"

	"github.com/nexo-tech/taskdog/internal/models"
	"github.com/nexo-tech/taskdog/internal/orgctx"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrCategoryNotFound  = errors.New("category not found")
	ErrCategoryDuplicate = errors.New("category already exists")
)

type CategoryRepo struct {
	coll *mongo.Collection
}

func NewCategoryRepo(coll *mongo.Collection) *CategoryRepo {
	return &CategoryRepo{coll: coll}
}

// EnsureIndexes creates required indexes for categories collection
func (r *CategoryRepo) EnsureIndexes(ctx context.Context) error {
	indexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "org_id", Value: 1}, {Key: "name", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{Keys: bson.D{{Key: "org_id", Value: 1}, {Key: "order", Value: 1}}},
	}
	_, err := r.coll.Indexes().CreateMany(ctx, indexes)
	if err != nil {
		return fmt.Errorf("create category indexes: %w", err)
	}
	return nil
}

// orgFilter returns a filter with org_id if present in context
func (r *CategoryRepo) orgFilter(ctx context.Context, filter bson.M) bson.M {
	if orgID, ok := orgctx.OrgIDFrom(ctx); ok {
		filter["org_id"] = orgID
	}
	return filter
}

// FindByName retrieves a category by its name
func (r *CategoryRepo) FindByName(ctx context.Context, name string) (*models.Category, error) {
	filter := r.orgFilter(ctx, bson.M{"name": name})
	var cat models.Category
	err := r.coll.FindOne(ctx, filter).Decode(&cat)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil // Not found, but not an error
	}
	if err != nil {
		return nil, fmt.Errorf("find category %s: %w", name, err)
	}
	return &cat, nil
}

// List returns all categories ordered by their order field
func (r *CategoryRepo) List(ctx context.Context) ([]*models.Category, error) {
	filter := r.orgFilter(ctx, bson.M{})
	opts := options.Find().SetSort(bson.D{{Key: "order", Value: 1}})

	cursor, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("find categories: %w", err)
	}
	defer cursor.Close(ctx)

	var categories []*models.Category
	if err := cursor.All(ctx, &categories); err != nil {
		return nil, fmt.Errorf("decode categories: %w", err)
	}
	return categories, nil
}

// GetOrCreate retrieves a category by name, creating it if it doesn't exist
func (r *CategoryRepo) GetOrCreate(ctx context.Context, name string) (*models.Category, error) {
	cat, err := r.FindByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if cat != nil {
		return cat, nil
	}

	// Get next order value
	filter := r.orgFilter(ctx, bson.M{})
	count, err := r.coll.CountDocuments(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("count categories: %w", err)
	}

	// Pick a color from defaults
	colorIndex := int(count) % len(models.DefaultCategoryColors)

	cat = &models.Category{
		ID:    primitive.NewObjectID(),
		Name:  name,
		Color: models.DefaultCategoryColors[colorIndex],
		Order: int(count),
	}

	// Set org from context
	if orgID, ok := orgctx.OrgIDFrom(ctx); ok {
		cat.OrgID = &orgID
	}

	_, err = r.coll.InsertOne(ctx, cat)
	if mongo.IsDuplicateKeyError(err) {
		// Race condition: another request created it
		return r.FindByName(ctx, name)
	}
	if err != nil {
		return nil, fmt.Errorf("insert category: %w", err)
	}
	return cat, nil
}

// Update modifies an existing category
func (r *CategoryRepo) Update(ctx context.Context, cat *models.Category) error {
	filter := r.orgFilter(ctx, bson.M{"_id": cat.ID})
	result, err := r.coll.ReplaceOne(ctx, filter, cat)
	if err != nil {
		return fmt.Errorf("update category: %w", err)
	}
	if result.MatchedCount == 0 {
		return ErrCategoryNotFound
	}
	return nil
}

// Delete removes a category
func (r *CategoryRepo) Delete(ctx context.Context, id primitive.ObjectID) error {
	filter := r.orgFilter(ctx, bson.M{"_id": id})
	result, err := r.coll.DeleteOne(ctx, filter)
	if err != nil {
		return fmt.Errorf("delete category: %w", err)
	}
	if result.DeletedCount == 0 {
		return ErrCategoryNotFound
	}
	return nil
}

// BackfillOrgID sets org_id on all documents that don't have one
func (r *CategoryRepo) BackfillOrgID(ctx context.Context, orgID primitive.ObjectID) (int64, error) {
	filter := bson.M{"org_id": bson.M{"$exists": false}}
	update := bson.M{"$set": bson.M{"org_id": orgID}}
	result, err := r.coll.UpdateMany(ctx, filter, update)
	if err != nil {
		return 0, fmt.Errorf("backfill category org_id: %w", err)
	}
	return result.ModifiedCount, nil
}
