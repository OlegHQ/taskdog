package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/nexo-tech/taskdog/internal/models"
	"github.com/nexo-tech/taskdog/internal/repo"
	"github.com/nexo-tech/taskdog/internal/service"
)

type GroupHandlers struct {
	groups *repo.GroupRepo
	tasks  *repo.TaskRepo
	board  *service.BoardService
}

func NewGroupHandlers(groups *repo.GroupRepo, tasks *repo.TaskRepo, board *service.BoardService) *GroupHandlers {
	return &GroupHandlers{groups: groups, tasks: tasks, board: board}
}

// CreateGroupRequest is the JSON body for creating a group
type CreateGroupRequest struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Priority    string `json:"priority,omitempty"`
	Category    string `json:"category,omitempty"`
	Color       string `json:"color,omitempty"`
}

// UpdateGroupRequest is the JSON body for updating a group
type UpdateGroupRequest struct {
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	Priority    *string `json:"priority,omitempty"`
	Category    *string `json:"category,omitempty"`
	Color       *string `json:"color,omitempty"`
}

// HandleListGroups returns all active groups with progress
// GET /api/groups
func (h *GroupHandlers) HandleListGroups(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	groups, err := h.groups.ListActive(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Get task counts for each group
	groupCounts, err := h.tasks.CountByGroupAndStatus(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Build response with progress
	result := make([]*models.GroupWithProgress, len(groups))
	for i, g := range groups {
		gwp := &models.GroupWithProgress{Group: *g}
		if stats, ok := groupCounts[g.ID]; ok {
			gwp.TotalTasks = stats.Total
			gwp.CompletedTasks = stats.Completed
		}
		result[i] = gwp
	}

	writeJSON(w, result)
}

// HandleGetGroup returns a single group by ID with its tasks
// GET /api/groups/{id}
func (h *GroupHandlers) HandleGetGroup(w http.ResponseWriter, r *http.Request) {
	id, err := getObjectID(r, "id")
	if err != nil {
		http.Error(w, "invalid group ID", http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	group, err := h.groups.FindByID(ctx, id)
	if err == repo.ErrGroupNotFound {
		http.Error(w, "group not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Get tasks for this group
	tasks, err := h.tasks.ListByGroup(ctx, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	response := struct {
		*models.Group
		Tasks []*models.Task `json:"tasks"`
	}{
		Group: group,
		Tasks: tasks,
	}

	writeJSON(w, response)
}

// HandleCreateGroup creates a new group
// POST /api/groups
// Accepts both JSON and form data (for HTMX forms)
func (h *GroupHandlers) HandleCreateGroup(w http.ResponseWriter, r *http.Request) {
	var req CreateGroupRequest
	if err := decodeRequest(r, &req); err != nil {
		http.Error(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}

	if req.Title == "" {
		http.Error(w, "title is required", http.StatusBadRequest)
		return
	}

	group := &models.Group{
		Title:       req.Title,
		Description: req.Description,
		Priority:    req.Priority,
		Category:    req.Category,
		Color:       req.Color,
	}

	if err := h.board.CreateGroup(r.Context(), group); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// For HTMX requests, return 200 OK (modal closes and triggers refresh)
	if isHTMX(r) {
		w.WriteHeader(http.StatusOK)
		return
	}

	w.WriteHeader(http.StatusCreated)
	writeJSON(w, group)
}

// HandleUpdateGroup updates an existing group
// PUT /api/groups/{id}
func (h *GroupHandlers) HandleUpdateGroup(w http.ResponseWriter, r *http.Request) {
	id, err := getObjectID(r, "id")
	if err != nil {
		http.Error(w, "invalid group ID", http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	group, err := h.groups.FindByID(ctx, id)
	if err == repo.ErrGroupNotFound {
		http.Error(w, "group not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var req UpdateGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	// Apply updates
	if req.Title != nil {
		group.Title = *req.Title
	}
	if req.Description != nil {
		group.Description = *req.Description
	}
	if req.Priority != nil {
		group.Priority = *req.Priority
	}
	if req.Category != nil {
		group.Category = *req.Category
	}
	if req.Color != nil {
		group.Color = *req.Color
	}

	if err := h.groups.Update(ctx, group); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, group)
}

// HandleArchiveGroup archives a group
// POST /api/groups/{id}/archive
func (h *GroupHandlers) HandleArchiveGroup(w http.ResponseWriter, r *http.Request) {
	id, err := getObjectID(r, "id")
	if err != nil {
		http.Error(w, "invalid group ID", http.StatusBadRequest)
		return
	}

	if err := h.groups.Archive(r.Context(), id); err != nil {
		if err == repo.ErrGroupNotFound {
			http.Error(w, "group not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// HandleDeleteGroup deletes a group and all its tasks (cascade delete)
// DELETE /api/groups/{id}
func (h *GroupHandlers) HandleDeleteGroup(w http.ResponseWriter, r *http.Request) {
	id, err := getObjectID(r, "id")
	if err != nil {
		http.Error(w, "invalid group ID", http.StatusBadRequest)
		return
	}

	ctx := r.Context()

	// Cascade delete: remove all tasks in this group first
	_, err = h.tasks.DeleteByGroup(ctx, id)
	if err != nil {
		http.Error(w, "failed to delete group tasks: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Now delete the group itself
	if err := h.groups.Delete(ctx, id); err != nil {
		if err == repo.ErrGroupNotFound {
			http.Error(w, "group not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// For HTMX requests, return 200 OK
	if isHTMX(r) {
		w.WriteHeader(http.StatusOK)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// HandleGetGroupProgress returns completion stats for a group
// GET /api/groups/{id}/progress
func (h *GroupHandlers) HandleGetGroupProgress(w http.ResponseWriter, r *http.Request) {
	id, err := getObjectID(r, "id")
	if err != nil {
		http.Error(w, "invalid group ID", http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	group, err := h.groups.FindByID(ctx, id)
	if err == repo.ErrGroupNotFound {
		http.Error(w, "group not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	groupCounts, err := h.tasks.CountByGroupAndStatus(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	gwp := &models.GroupWithProgress{Group: *group}
	if stats, ok := groupCounts[group.ID]; ok {
		gwp.TotalTasks = stats.Total
		gwp.CompletedTasks = stats.Completed
	}

	writeJSON(w, gwp)
}
