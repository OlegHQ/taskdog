package repo

import (
	"context"
	"fmt"
	"time"

	"github.com/nexo-tech/taskdog/internal/models"
	"github.com/nexo-tech/taskdog/internal/orgctx"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type ScratchpadRepo struct {
	coll *mongo.Collection
}

func NewScratchpadRepo(coll *mongo.Collection) *ScratchpadRepo {
	return &ScratchpadRepo{coll: coll}
}

// EnsureIndexes creates required indexes for scratchpads collection
func (r *ScratchpadRepo) EnsureIndexes(ctx context.Context) error {
	indexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "org_id", Value: 1}, {Key: "day_date", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
	}
	_, err := r.coll.Indexes().CreateMany(ctx, indexes)
	if err != nil {
		return fmt.Errorf("create scratchpad indexes: %w", err)
	}
	return nil
}

// orgFilter returns a filter with org_id if present in context
func (r *ScratchpadRepo) orgFilter(ctx context.Context, filter bson.M) bson.M {
	if orgID, ok := orgctx.OrgIDFrom(ctx); ok {
		filter["org_id"] = orgID
	}
	return filter
}

// GetByDate retrieves the scratchpad for a specific day
func (r *ScratchpadRepo) GetByDate(ctx context.Context, dayDate string) (*models.Scratchpad, error) {
	filter := r.orgFilter(ctx, bson.M{"day_date": dayDate})
	var sp models.Scratchpad
	err := r.coll.FindOne(ctx, filter).Decode(&sp)
	if err == mongo.ErrNoDocuments {
		return nil, nil // No scratchpad for this day yet
	}
	if err != nil {
		return nil, fmt.Errorf("find scratchpad for %s: %w", dayDate, err)
	}
	return &sp, nil
}

// GetOrCreate retrieves the scratchpad for a day, creating it if it doesn't exist
func (r *ScratchpadRepo) GetOrCreate(ctx context.Context, dayDate string) (*models.Scratchpad, error) {
	sp, err := r.GetByDate(ctx, dayDate)
	if err != nil {
		return nil, err
	}
	if sp != nil {
		return sp, nil
	}

	// Create new scratchpad for this day
	sp = &models.Scratchpad{
		ID:        primitive.NewObjectID(),
		DayDate:   dayDate,
		Content:   "",
		UpdatedAt: time.Now(),
		UpdatedBy: models.UpdatedByUser,
	}

	// Set org from context
	if orgID, ok := orgctx.OrgIDFrom(ctx); ok {
		sp.OrgID = &orgID
	}

	_, err = r.coll.InsertOne(ctx, sp)
	if err != nil {
		return nil, fmt.Errorf("create scratchpad: %w", err)
	}
	return sp, nil
}

// Update modifies the scratchpad content
func (r *ScratchpadRepo) Update(ctx context.Context, dayDate, content, updatedBy string) error {
	filter := r.orgFilter(ctx, bson.M{"day_date": dayDate})
	update := bson.M{"$set": bson.M{
		"content":    content,
		"updated_at": time.Now(),
		"updated_by": updatedBy,
	}}

	// Also set org_id in case upsert happens
	if orgID, ok := orgctx.OrgIDFrom(ctx); ok {
		update["$setOnInsert"] = bson.M{"org_id": orgID}
	}

	opts := options.Update().SetUpsert(true)
	_, err := r.coll.UpdateOne(ctx, filter, update, opts)
	if err != nil {
		return fmt.Errorf("update scratchpad: %w", err)
	}
	return nil
}

// ListRecent returns the most recent scratchpads
func (r *ScratchpadRepo) ListRecent(ctx context.Context, limit int) ([]*models.Scratchpad, error) {
	filter := r.orgFilter(ctx, bson.M{})
	opts := options.Find().
		SetSort(bson.D{{Key: "day_date", Value: -1}}).
		SetLimit(int64(limit))

	cursor, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("find scratchpads: %w", err)
	}
	defer cursor.Close(ctx)

	var scratchpads []*models.Scratchpad
	if err := cursor.All(ctx, &scratchpads); err != nil {
		return nil, fmt.Errorf("decode scratchpads: %w", err)
	}
	return scratchpads, nil
}

// BackfillOrgID sets org_id on all documents that don't have one
func (r *ScratchpadRepo) BackfillOrgID(ctx context.Context, orgID primitive.ObjectID) (int64, error) {
	filter := bson.M{"org_id": bson.M{"$exists": false}}
	update := bson.M{"$set": bson.M{"org_id": orgID}}
	result, err := r.coll.UpdateMany(ctx, filter, update)
	if err != nil {
		return 0, fmt.Errorf("backfill scratchpad org_id: %w", err)
	}
	return result.ModifiedCount, nil
}
