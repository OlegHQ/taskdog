package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Org represents an organization/tenant
type Org struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Slug      string             `bson:"slug" json:"slug"`
	Name      string             `bson:"name" json:"name"`
	CreatedAt time.Time          `bson:"created_at" json:"createdAt"`
}

// DefaultOrgSlug is the slug for the default organization
const DefaultOrgSlug = "default"
