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
	ErrSnapshotNotFound = errors.New("snapshot not found")
)

type SnapshotRepo struct {
	coll *mongo.Collection
}

func NewSnapshotRepo(coll *mongo.Collection) *SnapshotRepo {
	return &SnapshotRepo{coll: coll}
}

// EnsureIndexes creates required indexes for snapshots collection
func (r *SnapshotRepo) EnsureIndexes(ctx context.Context) error {
	indexes := []mongo.IndexModel{
		{Keys: bson.D{{Key: "day_date", Value: -1}}},
		{Keys: bson.D{{Key: "org_id", Value: 1}}},
		{Keys: bson.D{{Key: "org_id", Value: 1}, {Key: "day_date", Value: -1}}},
	}
	_, err := r.coll.Indexes().CreateMany(ctx, indexes)
	if err != nil {
		return fmt.Errorf("create snapshot indexes: %w", err)
	}
	return nil
}

// orgFilter returns a filter with org_id if present in context
func (r *SnapshotRepo) orgFilter(ctx context.Context, filter bson.M) bson.M {
	if orgID, ok := orgctx.OrgIDFrom(ctx); ok {
		filter["org_id"] = orgID
	}
	return filter
}

// GetByDate retrieves the snapshot for a specific day
func (r *SnapshotRepo) GetByDate(ctx context.Context, dayDate string) (*models.DaySnapshot, error) {
	filter := r.orgFilter(ctx, bson.M{"day_date": dayDate})
	var snapshot models.DaySnapshot
	err := r.coll.FindOne(ctx, filter).Decode(&snapshot)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrSnapshotNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find snapshot for %s: %w", dayDate, err)
	}
	return &snapshot, nil
}

// Insert creates a new snapshot
func (r *SnapshotRepo) Insert(ctx context.Context, snapshot *models.DaySnapshot) error {
	snapshot.ID = primitive.NewObjectID()
	snapshot.CreatedAt = time.Now()

	// Set org from context
	if orgID, ok := orgctx.OrgIDFrom(ctx); ok {
		snapshot.OrgID = &orgID
	}

	_, err := r.coll.InsertOne(ctx, snapshot)
	if err != nil {
		return fmt.Errorf("insert snapshot: %w", err)
	}
	return nil
}

// ListRecent returns the most recent snapshots
func (r *SnapshotRepo) ListRecent(ctx context.Context, limit int) ([]*models.DaySnapshot, error) {
	filter := r.orgFilter(ctx, bson.M{})
	opts := options.Find().
		SetSort(bson.D{{Key: "day_date", Value: -1}}).
		SetLimit(int64(limit))

	cursor, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("find snapshots: %w", err)
	}
	defer cursor.Close(ctx)

	var snapshots []*models.DaySnapshot
	if err := cursor.All(ctx, &snapshots); err != nil {
		return nil, fmt.Errorf("decode snapshots: %w", err)
	}
	return snapshots, nil
}

// Delete removes a snapshot
func (r *SnapshotRepo) Delete(ctx context.Context, id primitive.ObjectID) error {
	filter := r.orgFilter(ctx, bson.M{"_id": id})
	result, err := r.coll.DeleteOne(ctx, filter)
	if err != nil {
		return fmt.Errorf("delete snapshot: %w", err)
	}
	if result.DeletedCount == 0 {
		return ErrSnapshotNotFound
	}
	return nil
}

// BackfillOrgID sets org_id on all documents that don't have one
func (r *SnapshotRepo) BackfillOrgID(ctx context.Context, orgID primitive.ObjectID) (int64, error) {
	filter := bson.M{"org_id": bson.M{"$exists": false}}
	update := bson.M{"$set": bson.M{"org_id": orgID}}
	result, err := r.coll.UpdateMany(ctx, filter, update)
	if err != nil {
		return 0, fmt.Errorf("backfill snapshot org_id: %w", err)
	}
	return result.ModifiedCount, nil
}
