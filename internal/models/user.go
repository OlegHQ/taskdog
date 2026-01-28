package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// User represents an admin user for an organization
type User struct {
	ID           primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	OrgID        primitive.ObjectID `bson:"org_id" json:"orgId"`
	Username     string             `bson:"username" json:"username"`
	PasswordHash string             `bson:"password_hash" json:"-"`
	CreatedAt    time.Time          `bson:"created_at" json:"createdAt"`
	LastLoginAt  *time.Time         `bson:"last_login_at,omitempty" json:"lastLoginAt,omitempty"`
}

// DefaultAdminUsername is the default admin username
const DefaultAdminUsername = "admin"

// DefaultAdminPassword is the default admin password (set during bootstrap)
const DefaultAdminPassword = "taskdog-admin-2026-01-18__Qp7uHc4vYw2nZ9kLm5sR8tX1"
