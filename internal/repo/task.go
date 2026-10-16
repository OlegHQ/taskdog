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
	ErrTaskNotFound = errors.New("task not found")
)

type TaskRepo struct {
	coll *mongo.Collection
}

func NewTaskRepo(coll *mongo.Collection) *TaskRepo {
	return &TaskRepo{coll: coll}
}

// EnsureIndexes creates required indexes for tasks collection
func (r *TaskRepo) EnsureIndexes(ctx context.Context) error {
	indexes := []mongo.IndexModel{
		{Keys: bson.D{{Key: "status", Value: 1}}},
		{Keys: bson.D{{Key: "day_date", Value: 1}}},
		{Keys: bson.D{{Key: "archived", Value: 1}}},
		{Keys: bson.D{{Key: "group_id", Value: 1}}},
		{Keys: bson.D{{Key: "parent_id", Value: 1}}},
		{Keys: bson.D{{Key: "category", Value: 1}}},
		{Keys: bson.D{{Key: "org_id", Value: 1}}},
		{Keys: bson.D{{Key: "org_id", Value: 1}, {Key: "archived", Value: 1}, {Key: "parent_id", Value: 1}}},
	}
	_, err := r.coll.Indexes().CreateMany(ctx, indexes)
	if err != nil {
		return fmt.Errorf("create task indexes: %w", err)
	}
	return nil
}

// orgFilter returns a filter with org_id if present in context
func (r *TaskRepo) orgFilter(ctx context.Context, filter bson.M) bson.M {
	if orgID, ok := orgctx.OrgIDFrom(ctx); ok {
		filter["org_id"] = orgID
	}
	return filter
}

// FindByID retrieves a task by its ID
func (r *TaskRepo) FindByID(ctx context.Context, id primitive.ObjectID) (*models.Task, error) {
	filter := r.orgFilter(ctx, bson.M{"_id": id})
	var task models.Task
	err := r.coll.FindOne(ctx, filter).Decode(&task)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrTaskNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find task %s: %w", id.Hex(), err)
	}
	return &task, nil
}

// ListActive returns all non-archived tasks for the current board
func (r *TaskRepo) ListActive(ctx context.Context) ([]*models.Task, error) {
	filter := r.orgFilter(ctx, bson.M{"archived": false, "parent_id": nil})
	return r.find(ctx, filter)
}

// ListByStatus returns tasks with a specific status
func (r *TaskRepo) ListByStatus(ctx context.Context, status string) ([]*models.Task, error) {
	filter := r.orgFilter(ctx, bson.M{"status": status, "archived": false, "parent_id": nil})
	return r.find(ctx, filter)
}

// ListByGroup returns all tasks in a group
func (r *TaskRepo) ListByGroup(ctx context.Context, groupID primitive.ObjectID) ([]*models.Task, error) {
	filter := r.orgFilter(ctx, bson.M{"group_id": groupID, "archived": false})
	return r.find(ctx, filter)
}

// ListSubtasks returns all subtasks for a parent task
func (r *TaskRepo) ListSubtasks(ctx context.Context, parentID primitive.ObjectID) ([]*models.Task, error) {
	filter := r.orgFilter(ctx, bson.M{"parent_id": parentID, "archived": false})
	return r.find(ctx, filter)
}

// ListByCategory returns tasks with a specific category
func (r *TaskRepo) ListByCategory(ctx context.Context, category string) ([]*models.Task, error) {
	filter := r.orgFilter(ctx, bson.M{"category": category, "archived": false, "parent_id": nil})
	return r.find(ctx, filter)
}

// ListArchived returns archived tasks, optionally filtered by day
func (r *TaskRepo) ListArchived(ctx context.Context, dayDate string) ([]*models.Task, error) {
	filter := r.orgFilter(ctx, bson.M{"archived": true})
	if dayDate != "" {
		filter["day_date"] = dayDate
	}
	opts := options.Find().SetSort(bson.D{{Key: "archived_at", Value: -1}})
	return r.findWithOpts(ctx, filter, opts)
}

func (r *TaskRepo) find(ctx context.Context, filter bson.M) ([]*models.Task, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}})
	return r.findWithOpts(ctx, filter, opts)
}

func (r *TaskRepo) findWithOpts(ctx context.Context, filter bson.M, opts *options.FindOptions) ([]*models.Task, error) {
	cursor, err := r.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("find tasks: %w", err)
	}
	defer cursor.Close(ctx)

	var tasks []*models.Task
	if err := cursor.All(ctx, &tasks); err != nil {
		return nil, fmt.Errorf("decode tasks: %w", err)
	}
	return tasks, nil
}

// Insert creates a new task
func (r *TaskRepo) Insert(ctx context.Context, task *models.Task) error {
	task.ID = primitive.NewObjectID()
	task.CreatedAt = time.Now()
	task.Archived = false

	// Set org from context if not already set
	if task.OrgID == nil {
		if orgID, ok := orgctx.OrgIDFrom(ctx); ok {
			task.OrgID = &orgID
		}
	}

	_, err := r.coll.InsertOne(ctx, task)
	if err != nil {
		return fmt.Errorf("insert task: %w", err)
	}
	return nil
}

// Update modifies an existing task
func (r *TaskRepo) Update(ctx context.Context, task *models.Task) error {
	filter := r.orgFilter(ctx, bson.M{"_id": task.ID})
	result, err := r.coll.ReplaceOne(ctx, filter, task)
	if err != nil {
		return fmt.Errorf("update task: %w", err)
	}
	if result.MatchedCount == 0 {
		return ErrTaskNotFound
	}
	return nil
}

// UpdateStatus changes only the status of a task
func (r *TaskRepo) UpdateStatus(ctx context.Context, id primitive.ObjectID, status string) error {
	filter := r.orgFilter(ctx, bson.M{"_id": id})
	update := bson.M{"$set": bson.M{"status": status}}
	if status == models.StatusDone {
		now := time.Now()
		update["$set"].(bson.M)["completed_at"] = now
	}

	result, err := r.coll.UpdateOne(ctx, filter, update)
	if err != nil {
		return fmt.Errorf("update task status: %w", err)
	}
	if result.MatchedCount == 0 {
		return ErrTaskNotFound
	}
	return nil
}

// Archive marks a task as archived
func (r *TaskRepo) Archive(ctx context.Context, id primitive.ObjectID) error {
	filter := r.orgFilter(ctx, bson.M{"_id": id})
	now := time.Now()
	update := bson.M{"$set": bson.M{
		"archived":    true,
		"archived_at": now,
	}}

	result, err := r.coll.UpdateOne(ctx, filter, update)
	if err != nil {
		return fmt.Errorf("archive task: %w", err)
	}
	if result.MatchedCount == 0 {
		return ErrTaskNotFound
	}
	return nil
}

// ArchiveCompleted archives all completed tasks
func (r *TaskRepo) ArchiveCompleted(ctx context.Context) (int64, error) {
	filter := r.orgFilter(ctx, bson.M{"status": models.StatusDone, "archived": false})
	now := time.Now()
	update := bson.M{"$set": bson.M{
		"archived":    true,
		"archived_at": now,
	}}

	result, err := r.coll.UpdateMany(ctx, filter, update)
	if err != nil {
		return 0, fmt.Errorf("archive completed tasks: %w", err)
	}
	return result.ModifiedCount, nil
}

// UpdateDayDate updates the day_date for incomplete tasks (for replan)
func (r *TaskRepo) UpdateDayDate(ctx context.Context, newDate string) (int64, error) {
	filter := r.orgFilter(ctx, bson.M{
		"archived": false,
		"status":   bson.M{"$ne": models.StatusDone},
	})
	update := bson.M{"$set": bson.M{"day_date": newDate}}

	result, err := r.coll.UpdateMany(ctx, filter, update)
	if err != nil {
		return 0, fmt.Errorf("update day date: %w", err)
	}
	return result.ModifiedCount, nil
}

// SetHasSubtasks updates the has_subtasks flag on a parent task
func (r *TaskRepo) SetHasSubtasks(ctx context.Context, id primitive.ObjectID, hasSubtasks bool) error {
	filter := r.orgFilter(ctx, bson.M{"_id": id})
	update := bson.M{"$set": bson.M{"has_subtasks": hasSubtasks}}
	_, err := r.coll.UpdateOne(ctx, filter, update)
	if err != nil {
		return fmt.Errorf("set has_subtasks: %w", err)
	}
	return nil
}

// Delete removes a task permanently
func (r *TaskRepo) Delete(ctx context.Context, id primitive.ObjectID) error {
	filter := r.orgFilter(ctx, bson.M{"_id": id})
	result, err := r.coll.DeleteOne(ctx, filter)
	if err != nil {
		return fmt.Errorf("delete task: %w", err)
	}
	if result.DeletedCount == 0 {
		return ErrTaskNotFound
	}
	return nil
}

// DeleteByGroup removes all tasks in a group
func (r *TaskRepo) DeleteByGroup(ctx context.Context, groupID primitive.ObjectID) (int64, error) {
	filter := r.orgFilter(ctx, bson.M{"group_id": groupID})
	result, err := r.coll.DeleteMany(ctx, filter)
	if err != nil {
		return 0, fmt.Errorf("delete tasks by group: %w", err)
	}
	return result.DeletedCount, nil
}

// CountByStatus returns the count of tasks per status
func (r *TaskRepo) CountByStatus(ctx context.Context) (map[string]int64, error) {
	matchFilter := bson.M{"archived": false, "parent_id": nil}
	if orgID, ok := orgctx.OrgIDFrom(ctx); ok {
		matchFilter["org_id"] = orgID
	}

	pipeline := []bson.M{
		{"$match": matchFilter},
		{"$group": bson.M{
			"_id":   "$status",
			"count": bson.M{"$sum": 1},
		}},
	}

	cursor, err := r.coll.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, fmt.Errorf("aggregate task counts: %w", err)
	}
	defer cursor.Close(ctx)

	var results []struct {
		Status string `bson:"_id"`
		Count  int64  `bson:"count"`
	}
	if err := cursor.All(ctx, &results); err != nil {
		return nil, fmt.Errorf("decode task counts: %w", err)
	}

	counts := make(map[string]int64)
	for _, r := range results {
		counts[r.Status] = r.Count
	}
	return counts, nil
}

// CountByGroupAndStatus returns completed/total counts per group
func (r *TaskRepo) CountByGroupAndStatus(ctx context.Context) (map[primitive.ObjectID]struct{ Total, Completed int }, error) {
	matchFilter := bson.M{"archived": false, "group_id": bson.M{"$ne": nil}}
	if orgID, ok := orgctx.OrgIDFrom(ctx); ok {
		matchFilter["org_id"] = orgID
	}

	pipeline := []bson.M{
		{"$match": matchFilter},
		{"$group": bson.M{
			"_id":   "$group_id",
			"total": bson.M{"$sum": 1},
			"completed": bson.M{"$sum": bson.M{
				"$cond": bson.A{bson.M{"$eq": bson.A{"$status", models.StatusDone}}, 1, 0},
			}},
		}},
	}

	cursor, err := r.coll.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, fmt.Errorf("aggregate group counts: %w", err)
	}
	defer cursor.Close(ctx)

	var results []struct {
		GroupID   primitive.ObjectID `bson:"_id"`
		Total     int                `bson:"total"`
		Completed int                `bson:"completed"`
	}
	if err := cursor.All(ctx, &results); err != nil {
		return nil, fmt.Errorf("decode group counts: %w", err)
	}

	counts := make(map[primitive.ObjectID]struct{ Total, Completed int })
	for _, r := range results {
		counts[r.GroupID] = struct{ Total, Completed int }{r.Total, r.Completed}
	}
	return counts, nil
}

// BackfillOrgID sets org_id on all documents that don't have one
func (r *TaskRepo) BackfillOrgID(ctx context.Context, orgID primitive.ObjectID) (int64, error) {
	filter := bson.M{"org_id": bson.M{"$exists": false}}
	update := bson.M{"$set": bson.M{"org_id": orgID}}
	result, err := r.coll.UpdateMany(ctx, filter, update)
	if err != nil {
		return 0, fmt.Errorf("backfill task org_id: %w", err)
	}
	return result.ModifiedCount, nil
}
