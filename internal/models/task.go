package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Task status constants
const (
	StatusBacklog    = "backlog"
	StatusToday      = "today"
	StatusInProgress = "in_progress"
	StatusDeferred   = "deferred"
	StatusDone       = "done"
)

// Priority constants
const (
	PriorityP0 = "P0"
	PriorityP1 = "P1"
	PriorityP2 = "P2"
	PriorityP3 = "P3"
	PriorityP4 = "P4"
)

// Task represents a single actionable item on the Kanban board
type Task struct {
	ID          primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	OrgID       *primitive.ObjectID `bson:"org_id,omitempty" json:"orgId,omitempty"`
	Title       string              `bson:"title" json:"title"`
	Description string              `bson:"description,omitempty" json:"description,omitempty"`
	Status      string              `bson:"status" json:"status"`
	Priority    string              `bson:"priority" json:"priority"`
	Category    string              `bson:"category,omitempty" json:"category,omitempty"`
	GroupID     *primitive.ObjectID `bson:"group_id,omitempty" json:"groupId,omitempty"`
	ParentID    *primitive.ObjectID `bson:"parent_id,omitempty" json:"parentId,omitempty"`
	HasSubtasks bool                `bson:"has_subtasks" json:"hasSubtasks"`
	CreatedAt   time.Time           `bson:"created_at" json:"createdAt"`
	CompletedAt *time.Time          `bson:"completed_at,omitempty" json:"completedAt,omitempty"`
	Archived    bool                `bson:"archived" json:"archived"`
	ArchivedAt  *time.Time          `bson:"archived_at,omitempty" json:"archivedAt,omitempty"`
	DayDate     string              `bson:"day_date" json:"dayDate"`
}

// IsValidStatus checks if the status is valid
func IsValidStatus(status string) bool {
	switch status {
	case StatusBacklog, StatusToday, StatusInProgress, StatusDeferred, StatusDone:
		return true
	}
	return false
}

// IsValidPriority checks if the priority is valid
func IsValidPriority(priority string) bool {
	switch priority {
	case PriorityP0, PriorityP1, PriorityP2, PriorityP3, PriorityP4:
		return true
	}
	return false
}

// AllStatuses returns all valid statuses in display order
func AllStatuses() []string {
	return []string{StatusBacklog, StatusToday, StatusInProgress, StatusDeferred, StatusDone}
}

// AllPriorities returns all valid priorities in order
func AllPriorities() []string {
	return []string{PriorityP0, PriorityP1, PriorityP2, PriorityP3, PriorityP4}
}
