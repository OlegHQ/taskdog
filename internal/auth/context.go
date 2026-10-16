package auth

// Re-export context helpers from orgctx to avoid breaking imports
import (
	"context"

	"github.com/nexo-tech/taskdog/internal/orgctx"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// WithOrgID returns a context with the org ID set
func WithOrgID(ctx context.Context, orgID primitive.ObjectID) context.Context {
	return orgctx.WithOrgID(ctx, orgID)
}

// OrgIDFrom retrieves the org ID from context
func OrgIDFrom(ctx context.Context) (primitive.ObjectID, bool) {
	return orgctx.OrgIDFrom(ctx)
}

// MustOrgID retrieves the org ID from context or panics
func MustOrgID(ctx context.Context) primitive.ObjectID {
	return orgctx.MustOrgID(ctx)
}

// WithUserID returns a context with the user ID set
func WithUserID(ctx context.Context, userID primitive.ObjectID) context.Context {
	return orgctx.WithUserID(ctx, userID)
}

// UserIDFrom retrieves the user ID from context
func UserIDFrom(ctx context.Context) (primitive.ObjectID, bool) {
	return orgctx.UserIDFrom(ctx)
}
