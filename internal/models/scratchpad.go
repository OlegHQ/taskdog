package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Scratchpad update source constants
const (
	UpdatedByUser = "user"
	UpdatedByAI   = "ai"
)

// Scratchpad represents a per-day markdown notes area for priorities
type Scratchpad struct {
	ID        primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	OrgID     *primitive.ObjectID `bson:"org_id,omitempty" json:"orgId,omitempty"`
	DayDate   string              `bson:"day_date" json:"dayDate"` // "2026-01-17"
	Content   string              `bson:"content" json:"content"`  // Markdown content
	UpdatedAt time.Time           `bson:"updated_at" json:"updatedAt"`
	UpdatedBy string              `bson:"updated_by" json:"updatedBy"` // "user" or "ai"
}
