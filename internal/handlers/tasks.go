package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/nexo-tech/taskdog/internal/models"
	"github.com/nexo-tech/taskdog/internal/repo"
	"github.com/nexo-tech/taskdog/internal/service"
	"github.com/nexo-tech/taskdog/views/components"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type TaskHandlers struct {
	tasks *repo.TaskRepo
	board *service.BoardService
}

func NewTaskHandlers(tasks *repo.TaskRepo, board *service.BoardService) *TaskHandlers {
	return &TaskHandlers{tasks: tasks, board: board}
}

// CreateTaskRequest is the JSON body for creating a task
type CreateTaskRequest struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Status      string `json:"status,omitempty"`
	Priority    string `json:"priority,omitempty"`
	Category    string `json:"category,omitempty"`
	GroupID     string `json:"groupId,omitempty"`
	ParentID    string `json:"parentId,omitempty"`
}

// UpdateTaskRequest is the JSON body for updating a task
type UpdateTaskRequest struct {
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	Status      *string `json:"status,omitempty"`
	Priority    *string `json:"priority,omitempty"`
	Category    *string `json:"category,omitempty"`
	GroupID     *string `json:"groupId,omitempty"`
}

// HandleListTasks returns all active tasks
// GET /api/tasks
func (h *TaskHandlers) HandleListTasks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Check for filters
	status := r.URL.Query().Get("status")
	category := r.URL.Query().Get("category")
	parentID := r.URL.Query().Get("parentId")

	var tasks []*models.Task
	var err error

	if parentID != "" {
		pid, perr := primitive.ObjectIDFromHex(parentID)
		if perr != nil {
			http.Error(w, "invalid parent ID", http.StatusBadRequest)
			return
		}
		tasks, err = h.tasks.ListSubtasks(ctx, pid)
	} else if status != "" {
		tasks, err = h.tasks.ListByStatus(ctx, status)
	} else if category != "" {
		tasks, err = h.tasks.ListByCategory(ctx, category)
	} else {
		tasks, err = h.tasks.ListActive(ctx)
	}

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, tasks)
}

// HandleGetTask returns a single task by ID
// GET /api/tasks/{id}
func (h *TaskHandlers) HandleGetTask(w http.ResponseWriter, r *http.Request) {
	id, err := getObjectID(r, "id")
	if err != nil {
		http.Error(w, "invalid task ID", http.StatusBadRequest)
		return
	}

	task, err := h.tasks.FindByID(r.Context(), id)
	if err == repo.ErrTaskNotFound {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, task)
}

// HandleCreateTask creates a new task
// POST /api/tasks
// Accepts both JSON and form data (for HTMX forms)
func (h *TaskHandlers) HandleCreateTask(w http.ResponseWriter, r *http.Request) {
	var req CreateTaskRequest
	if err := decodeRequest(r, &req); err != nil {
		http.Error(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}

	if req.Title == "" {
		http.Error(w, "title is required", http.StatusBadRequest)
		return
	}

	task := &models.Task{
		Title:       req.Title,
		Description: req.Description,
		Status:      req.Status,
		Priority:    req.Priority,
		Category:    req.Category,
		DayDate:     time.Now().Format("2006-01-02"),
	}

	if req.GroupID != "" {
		gid, err := primitive.ObjectIDFromHex(req.GroupID)
		if err != nil {
			http.Error(w, "invalid group ID", http.StatusBadRequest)
			return
		}
		task.GroupID = &gid
	}

	if req.ParentID != "" {
		pid, err := primitive.ObjectIDFromHex(req.ParentID)
		if err != nil {
			http.Error(w, "invalid parent ID", http.StatusBadRequest)
			return
		}
		task.ParentID = &pid
	}

	if err := h.board.CreateTask(r.Context(), task); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// For HTMX requests, return rendered TaskCard HTML
	if isHTMX(r) {
		w.Header().Set("Content-Type", "text/html")
		components.TaskCard(task).Render(r.Context(), w)
		return
	}

	// For API requests, return JSON
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, task)
}

// HandleUpdateTask updates an existing task
// PUT /api/tasks/{id}
// Accepts both JSON and form data (for HTMX forms)
func (h *TaskHandlers) HandleUpdateTask(w http.ResponseWriter, r *http.Request) {
	id, err := getObjectID(r, "id")
	if err != nil {
		http.Error(w, "invalid task ID", http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	task, err := h.tasks.FindByID(ctx, id)
	if err == repo.ErrTaskNotFound {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var req UpdateTaskRequest
	if err := decodeRequest(r, &req); err != nil {
		http.Error(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Apply updates
	if req.Title != nil {
		task.Title = *req.Title
	}
	if req.Description != nil {
		task.Description = *req.Description
	}
	if req.Status != nil {
		if !models.IsValidStatus(*req.Status) {
			http.Error(w, "invalid status", http.StatusBadRequest)
			return
		}
		task.Status = *req.Status
		if *req.Status == models.StatusDone && task.CompletedAt == nil {
			now := time.Now()
			task.CompletedAt = &now
		}
	}
	if req.Priority != nil {
		if !models.IsValidPriority(*req.Priority) {
			http.Error(w, "invalid priority", http.StatusBadRequest)
			return
		}
		task.Priority = *req.Priority
	}
	if req.Category != nil {
		task.Category = *req.Category
	}
	if req.GroupID != nil {
		if *req.GroupID == "" {
			task.GroupID = nil
		} else {
			gid, err := primitive.ObjectIDFromHex(*req.GroupID)
			if err != nil {
				http.Error(w, "invalid group ID", http.StatusBadRequest)
				return
			}
			task.GroupID = &gid
		}
	}

	if err := h.tasks.Update(ctx, task); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// For HTMX requests, return 200 OK (modal closes and triggers refresh)
	if isHTMX(r) {
		w.WriteHeader(http.StatusOK)
		return
	}

	writeJSON(w, task)
}

// HandleUpdateTaskStatus updates just the status (for drag-drop)
// PATCH /api/tasks/{id}/status
func (h *TaskHandlers) HandleUpdateTaskStatus(w http.ResponseWriter, r *http.Request) {
	id, err := getObjectID(r, "id")
	if err != nil {
		http.Error(w, "invalid task ID", http.StatusBadRequest)
		return
	}

	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	if !models.IsValidStatus(req.Status) {
		http.Error(w, "invalid status", http.StatusBadRequest)
		return
	}

	if err := h.tasks.UpdateStatus(r.Context(), id, req.Status); err != nil {
		if err == repo.ErrTaskNotFound {
			http.Error(w, "task not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// HandleDeleteTask deletes a task
// DELETE /api/tasks/{id}
func (h *TaskHandlers) HandleDeleteTask(w http.ResponseWriter, r *http.Request) {
	id, err := getObjectID(r, "id")
	if err != nil {
		http.Error(w, "invalid task ID", http.StatusBadRequest)
		return
	}

	if err := h.tasks.Delete(r.Context(), id); err != nil {
		if err == repo.ErrTaskNotFound {
			http.Error(w, "task not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// HandleCompleteTask marks a task as done
// POST /api/tasks/{id}/complete
func (h *TaskHandlers) HandleCompleteTask(w http.ResponseWriter, r *http.Request) {
	id, err := getObjectID(r, "id")
	if err != nil {
		http.Error(w, "invalid task ID", http.StatusBadRequest)
		return
	}

	if err := h.tasks.UpdateStatus(r.Context(), id, models.StatusDone); err != nil {
		if err == repo.ErrTaskNotFound {
			http.Error(w, "task not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// HandleArchiveTask archives a task
// POST /api/tasks/{id}/archive
func (h *TaskHandlers) HandleArchiveTask(w http.ResponseWriter, r *http.Request) {
	id, err := getObjectID(r, "id")
	if err != nil {
		http.Error(w, "invalid task ID", http.StatusBadRequest)
		return
	}

	if err := h.tasks.Archive(r.Context(), id); err != nil {
		if err == repo.ErrTaskNotFound {
			http.Error(w, "task not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// HandleListArchivedTasks returns archived tasks
// GET /api/tasks/archived
func (h *TaskHandlers) HandleListArchivedTasks(w http.ResponseWriter, r *http.Request) {
	dayDate := r.URL.Query().Get("day")
	tasks, err := h.tasks.ListArchived(r.Context(), dayDate)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, tasks)
}
