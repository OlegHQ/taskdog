package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// DaySnapshot represents a markdown export of a day's state
type DaySnapshot struct {
	ID        primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	OrgID     *primitive.ObjectID `bson:"org_id,omitempty" json:"orgId,omitempty"`
	DayDate   string              `bson:"day_date" json:"dayDate"`
	Markdown  string              `bson:"markdown" json:"markdown"`
	CreatedAt time.Time           `bson:"created_at" json:"createdAt"`
}
