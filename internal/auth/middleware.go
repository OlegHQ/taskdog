package auth

import (
	"net/http"
	"strings"
	"time"

	"github.com/nexo-tech/taskdog/internal/models"
	"github.com/nexo-tech/taskdog/internal/repo"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Middleware provides auth middleware for HTTP handlers
type Middleware struct {
	apiKeys *repo.APIKeyRepo
}

// NewMiddleware creates a new auth middleware
func NewMiddleware(apiKeys *repo.APIKeyRepo) *Middleware {
	return &Middleware{
		apiKeys: apiKeys,
	}
}

// RequireLogin middleware requires a valid signed session cookie (stateless)
func (m *Middleware) RequireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(models.SessionCookieName)
		if err != nil || cookie.Value == "" {
			clearSessionCookie(w)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Verify signed cookie (stateless - no DB call)
		claims, err := VerifySession(cookie.Value)
		if err != nil {
			// Invalid or expired session
			clearSessionCookie(w)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Parse IDs from claims
		userID, orgID, err := claims.ParseIDs()
		if err != nil {
			clearSessionCookie(w)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Add org and user to context
		ctx := WithOrgID(r.Context(), orgID)
		ctx = WithUserID(ctx, userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireAPIKey middleware requires a valid Bearer token for MCP
func (m *Middleware) RequireAPIKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, "Authorization header required", http.StatusUnauthorized)
			return
		}

		// Expect "Bearer <token>"
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			http.Error(w, "Invalid authorization format; expected 'Bearer <token>'", http.StatusUnauthorized)
			return
		}

		rawToken := parts[1]
		apiKey, err := m.apiKeys.FindByToken(r.Context(), rawToken)
		if err != nil {
			http.Error(w, "Invalid or revoked API key", http.StatusUnauthorized)
			return
		}

		// Add org to context
		ctx := WithOrgID(r.Context(), apiKey.OrgID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// WithDefaultOrg middleware sets a default org in context for public routes
func (m *Middleware) WithDefaultOrg(defaultOrgID primitive.ObjectID) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := WithOrgID(r.Context(), defaultOrgID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// clearSessionCookie clears the session cookie
func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     models.SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})
}
