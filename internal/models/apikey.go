package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// APIKey represents an MCP API key for an organization
type APIKey struct {
	ID         primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	OrgID      primitive.ObjectID `bson:"org_id" json:"orgId"`
	Label      string             `bson:"label" json:"label"`
	TokenHash  string             `bson:"token_hash" json:"-"` // SHA-256 hash of raw token
	CreatedAt  time.Time          `bson:"created_at" json:"createdAt"`
	LastUsedAt *time.Time         `bson:"last_used_at,omitempty" json:"lastUsedAt,omitempty"`
	RevokedAt  *time.Time         `bson:"revoked_at,omitempty" json:"revokedAt,omitempty"`
}

// IsRevoked returns true if the API key has been revoked
func (k *APIKey) IsRevoked() bool {
	return k.RevokedAt != nil
}
