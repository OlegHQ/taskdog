package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Group represents a story/epic-like container for related tasks
type Group struct {
	ID          primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	OrgID       *primitive.ObjectID `bson:"org_id,omitempty" json:"orgId,omitempty"`
	Title       string              `bson:"title" json:"title"`
	Description string              `bson:"description,omitempty" json:"description,omitempty"`
	Priority    string              `bson:"priority" json:"priority"`
	Category    string              `bson:"category,omitempty" json:"category,omitempty"`
	Color       string              `bson:"color,omitempty" json:"color,omitempty"`
	CreatedAt   time.Time           `bson:"created_at" json:"createdAt"`
	Archived    bool                `bson:"archived" json:"archived"`
	ArchivedAt  *time.Time          `bson:"archived_at,omitempty" json:"archivedAt,omitempty"`
}

// GroupWithProgress adds task completion stats to a group
type GroupWithProgress struct {
	Group
	TotalTasks     int `json:"totalTasks"`
	CompletedTasks int `json:"completedTasks"`
}

// IsComplete returns true if all tasks in the group are done
func (g *GroupWithProgress) IsComplete() bool {
	return g.TotalTasks > 0 && g.TotalTasks == g.CompletedTasks
}

// ProgressPercent returns completion percentage
func (g *GroupWithProgress) ProgressPercent() int {
	if g.TotalTasks == 0 {
		return 0
	}
	return (g.CompletedTasks * 100) / g.TotalTasks
}
