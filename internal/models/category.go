package models

import (
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Category represents a user-configurable category for tasks
// Categories are auto-created when a task uses a new category name
type Category struct {
	ID    primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	OrgID *primitive.ObjectID `bson:"org_id,omitempty" json:"orgId,omitempty"`
	Name  string              `bson:"name" json:"name"`
	Color string              `bson:"color,omitempty" json:"color,omitempty"`
	Order int                 `bson:"order" json:"order"`
}

// Default category colors for auto-created categories
var DefaultCategoryColors = []string{
	"#3b82f6", // blue
	"#10b981", // green
	"#f59e0b", // amber
	"#ef4444", // red
	"#8b5cf6", // violet
	"#ec4899", // pink
	"#06b6d4", // cyan
	"#84cc16", // lime
}
