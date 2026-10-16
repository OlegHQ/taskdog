package handlers

import (
	"net/http"
	"time"

	"github.com/nexo-tech/taskdog/internal/auth"
	"github.com/nexo-tech/taskdog/internal/models"
	"github.com/nexo-tech/taskdog/internal/repo"
	"github.com/nexo-tech/taskdog/views/pages"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type AuthHandlers struct {
	users        *repo.UserRepo
	apiKeys      *repo.APIKeyRepo
	orgs         *repo.OrgRepo
	defaultOrgID primitive.ObjectID
}

func NewAuthHandlers(
	users *repo.UserRepo,
	apiKeys *repo.APIKeyRepo,
	orgs *repo.OrgRepo,
	defaultOrgID primitive.ObjectID,
) *AuthHandlers {
	return &AuthHandlers{
		users:        users,
		apiKeys:      apiKeys,
		orgs:         orgs,
		defaultOrgID: defaultOrgID,
	}
}

// HandleLoginPage renders the login form
// GET /login
func (h *AuthHandlers) HandleLoginPage(w http.ResponseWriter, r *http.Request) {
	// If already logged in, redirect to board
	cookie, err := r.Cookie(models.SessionCookieName)
	if err == nil && cookie.Value != "" {
		if _, err := auth.VerifySession(cookie.Value); err == nil {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
	}
	pages.LoginPage("").Render(r.Context(), w)
}

// HandleLogin processes the login form
// POST /login
func (h *AuthHandlers) HandleLogin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		pages.LoginPage("Invalid form data").Render(r.Context(), w)
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")

	user, err := h.users.Authenticate(r.Context(), h.defaultOrgID, username, password)
	if err != nil {
		pages.LoginPage("Invalid username or password").Render(r.Context(), w)
		return
	}

	// Create signed session cookie (stateless - no DB)
	cookieValue, exp, err := auth.SignSession(user.ID, user.OrgID)
	if err != nil {
		pages.LoginPage("Failed to create session").Render(r.Context(), w)
		return
	}

	// Set cookie
	http.SetCookie(w, &http.Cookie{
		Name:     models.SessionCookieName,
		Value:    cookieValue,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  exp,
	})

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// HandleLogout clears the session
// POST /logout
func (h *AuthHandlers) HandleLogout(w http.ResponseWriter, r *http.Request) {
	// Clear cookie (stateless - no DB call needed)
	http.SetCookie(w, &http.Cookie{
		Name:     models.SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})

	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// HandleOrgPage renders the organization admin page
// GET /org (requires login)
func (h *AuthHandlers) HandleOrgPage(w http.ResponseWriter, r *http.Request) {
	orgID, _ := auth.OrgIDFrom(r.Context())

	org, err := h.orgs.FindByID(r.Context(), orgID)
	if err != nil {
		http.Error(w, "Organization not found", http.StatusInternalServerError)
		return
	}

	keys, err := h.apiKeys.ListByOrg(r.Context(), orgID)
	if err != nil {
		http.Error(w, "Failed to list API keys", http.StatusInternalServerError)
		return
	}

	// Check for newly created token in query param (set by redirect after create)
	newToken := r.URL.Query().Get("new_token")

	data := pages.OrgPageData{
		Org:      org,
		APIKeys:  keys,
		NewToken: newToken,
	}

	pages.OrgPage(data).Render(r.Context(), w)
}

// HandleCreateAPIKey creates a new API key
// POST /api/org/keys (requires login)
func (h *AuthHandlers) HandleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	orgID, _ := auth.OrgIDFrom(r.Context())

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	label := r.FormValue("label")
	if label == "" {
		label = "Unnamed Key"
	}

	_, rawToken, err := h.apiKeys.Create(r.Context(), orgID, label)
	if err != nil {
		http.Error(w, "Failed to create API key", http.StatusInternalServerError)
		return
	}

	// Redirect back to org page with the new token in query (shown once)
	http.Redirect(w, r, "/org?new_token="+rawToken, http.StatusSeeOther)
}

// HandleRevokeAPIKey revokes an API key
// POST /api/org/keys/{id}/revoke (requires login)
func (h *AuthHandlers) HandleRevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	keyID, err := getObjectID(r, "id")
	if err != nil {
		http.Error(w, "Invalid key ID", http.StatusBadRequest)
		return
	}

	if err := h.apiKeys.Revoke(r.Context(), keyID); err != nil {
		http.Error(w, "Failed to revoke API key", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/org", http.StatusSeeOther)
}
