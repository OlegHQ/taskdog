package repo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nexo-tech/taskdog/internal/models"
	"github.com/nexo-tech/taskdog/internal/orgctx"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrGroupNotFound = errors.New("group not found")
)

type GroupRepo struct {
	coll *mongo.Collection
}

func NewGroupRepo(coll *mongo.Collection) *GroupRepo {
	return &GroupRepo{coll: coll}
}

// EnsureIndexes creates required indexes for groups collection
func (r *GroupRepo) EnsureIndexes(ctx context.Context) error {
	indexes := []mongo.IndexModel{
		{Keys: bson.D{{Key: "archived", Value: 1}}},
		{Keys: bson.D{{Key: "category", Value: 1}}},
		{Keys: bson.D{{Key: "org_id", Value: 1}}},
		{Keys: bson.D{{Key: "org_id", Value: 1}, {Key: "archived", Value: 1}}},
	}
	_, err := r.coll.Indexes().CreateMany(ctx, indexes)
	if err != nil {
		return fmt.Errorf("create group indexes: %w", err)
	}
	return nil
}

// orgFilter returns a filter with org_id if present in context
func (r *GroupRepo) orgFilter(ctx context.Context, filter bson.M) bson.M {
	if orgID, ok := orgctx.OrgIDFrom(ctx); ok {
		filter["org_id"] = orgID
	}
	return filter
}

// FindByID retrieves a group by its ID
func (r *GroupRepo) FindByID(ctx context.Context, id primitive.ObjectID) (*models.Group, error) {
	filter := r.orgFilter(ctx, bson.M{"_id": id})
	var group models.Group
	err := r.coll.FindOne(ctx, filter).Decode(&group)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrGroupNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find group %s: %w", id.Hex(), err)
	}
	return &group, nil
}

// ListActive returns all non-archived groups
func (r *GroupRepo) ListActive(ctx context.Context) ([]*models.Group, error) {
	filter := r.orgFilter(ctx, bson.M{"archived": false})
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}})

	cursor, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("find groups: %w", err)
	}
	defer cursor.Close(ctx)

	var groups []*models.Group
	if err := cursor.All(ctx, &groups); err != nil {
		return nil, fmt.Errorf("decode groups: %w", err)
	}
	return groups, nil
}

// ListArchived returns archived groups
func (r *GroupRepo) ListArchived(ctx context.Context) ([]*models.Group, error) {
	filter := r.orgFilter(ctx, bson.M{"archived": true})
	opts := options.Find().SetSort(bson.D{{Key: "archived_at", Value: -1}})

	cursor, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("find archived groups: %w", err)
	}
	defer cursor.Close(ctx)

	var groups []*models.Group
	if err := cursor.All(ctx, &groups); err != nil {
		return nil, fmt.Errorf("decode archived groups: %w", err)
	}
	return groups, nil
}

// Insert creates a new group
func (r *GroupRepo) Insert(ctx context.Context, group *models.Group) error {
	group.ID = primitive.NewObjectID()
	group.CreatedAt = time.Now()
	group.Archived = false

	// Set org from context if not already set
	if group.OrgID == nil {
		if orgID, ok := orgctx.OrgIDFrom(ctx); ok {
			group.OrgID = &orgID
		}
	}

	_, err := r.coll.InsertOne(ctx, group)
	if err != nil {
		return fmt.Errorf("insert group: %w", err)
	}
	return nil
}

// Update modifies an existing group
func (r *GroupRepo) Update(ctx context.Context, group *models.Group) error {
	filter := r.orgFilter(ctx, bson.M{"_id": group.ID})
	result, err := r.coll.ReplaceOne(ctx, filter, group)
	if err != nil {
		return fmt.Errorf("update group: %w", err)
	}
	if result.MatchedCount == 0 {
		return ErrGroupNotFound
	}
	return nil
}

// Archive marks a group as archived
func (r *GroupRepo) Archive(ctx context.Context, id primitive.ObjectID) error {
	filter := r.orgFilter(ctx, bson.M{"_id": id})
	now := time.Now()
	update := bson.M{"$set": bson.M{
		"archived":    true,
		"archived_at": now,
	}}

	result, err := r.coll.UpdateOne(ctx, filter, update)
	if err != nil {
		return fmt.Errorf("archive group: %w", err)
	}
	if result.MatchedCount == 0 {
		return ErrGroupNotFound
	}
	return nil
}

// Delete removes a group permanently
func (r *GroupRepo) Delete(ctx context.Context, id primitive.ObjectID) error {
	filter := r.orgFilter(ctx, bson.M{"_id": id})
	result, err := r.coll.DeleteOne(ctx, filter)
	if err != nil {
		return fmt.Errorf("delete group: %w", err)
	}
	if result.DeletedCount == 0 {
		return ErrGroupNotFound
	}
	return nil
}

// BackfillOrgID sets org_id on all documents that don't have one
func (r *GroupRepo) BackfillOrgID(ctx context.Context, orgID primitive.ObjectID) (int64, error) {
	filter := bson.M{"org_id": bson.M{"$exists": false}}
	update := bson.M{"$set": bson.M{"org_id": orgID}}
	result, err := r.coll.UpdateMany(ctx, filter, update)
	if err != nil {
		return 0, fmt.Errorf("backfill group org_id: %w", err)
	}
	return result.ModifiedCount, nil
}
