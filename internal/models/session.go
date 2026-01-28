package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Session represents a browser login session
type Session struct {
	ID        string             `bson:"_id" json:"id"` // random session ID (used as cookie value)
	UserID    primitive.ObjectID `bson:"user_id" json:"userId"`
	OrgID     primitive.ObjectID `bson:"org_id" json:"orgId"`
	CreatedAt time.Time          `bson:"created_at" json:"createdAt"`
	ExpiresAt time.Time          `bson:"expires_at" json:"expiresAt"`
}

// SessionCookieName is the name of the session cookie
const SessionCookieName = "taskdog_session"

// SessionDuration is how long sessions last
const SessionDuration = 7 * 24 * time.Hour // 7 days
