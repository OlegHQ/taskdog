package orgctx

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type contextKey string

const (
	orgIDKey  contextKey = "orgID"
	userIDKey contextKey = "userID"
)

var (
	ErrNoOrgInContext  = errors.New("no organization in context")
	ErrNoUserInContext = errors.New("no user in context")
)

// WithOrgID returns a context with the org ID set
func WithOrgID(ctx context.Context, orgID primitive.ObjectID) context.Context {
	return context.WithValue(ctx, orgIDKey, orgID)
}

// OrgIDFrom retrieves the org ID from context
func OrgIDFrom(ctx context.Context) (primitive.ObjectID, bool) {
	orgID, ok := ctx.Value(orgIDKey).(primitive.ObjectID)
	return orgID, ok
}

// MustOrgID retrieves the org ID from context or panics
func MustOrgID(ctx context.Context) primitive.ObjectID {
	orgID, ok := OrgIDFrom(ctx)
	if !ok {
		panic(ErrNoOrgInContext)
	}
	return orgID
}

// WithUserID returns a context with the user ID set
func WithUserID(ctx context.Context, userID primitive.ObjectID) context.Context {
	return context.WithValue(ctx, userIDKey, userID)
}

// UserIDFrom retrieves the user ID from context
func UserIDFrom(ctx context.Context) (primitive.ObjectID, bool) {
	userID, ok := ctx.Value(userIDKey).(primitive.ObjectID)
	return userID, ok
}
