package handlers

import (
	"net/http"
	"time"

	"github.com/nexo-tech/taskdog/internal/models"
	"github.com/nexo-tech/taskdog/internal/repo"
	"github.com/nexo-tech/taskdog/internal/service"
	"github.com/nexo-tech/taskdog/views/pages"
)

type PageHandlers struct {
	tasks       *repo.TaskRepo
	groups      *repo.GroupRepo
	scratchpads *repo.ScratchpadRepo
	snapshots   *repo.SnapshotRepo
	categories  *repo.CategoryRepo
	board       *service.BoardService
}

func NewPageHandlers(
	tasks *repo.TaskRepo,
	groups *repo.GroupRepo,
	scratchpads *repo.ScratchpadRepo,
	snapshots *repo.SnapshotRepo,
	categories *repo.CategoryRepo,
	board *service.BoardService,
) *PageHandlers {
	return &PageHandlers{
		tasks:       tasks,
		groups:      groups,
		scratchpads: scratchpads,
		snapshots:   snapshots,
		categories:  categories,
		board:       board,
	}
}

// HandleBoardPage renders the main Kanban board
func (h *PageHandlers) HandleBoardPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	ctx := r.Context()
	today := time.Now().Format("2006-01-02")

	// Get view mode from query param
	viewMode := r.URL.Query().Get("view")
	if viewMode == "" {
		viewMode = "flat"
	}

	// Get tasks grouped by status
	tasksByStatus, err := h.board.GetTasksGroupedByStatus(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Get groups with progress
	groupsRaw, err := h.groups.ListActive(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	groupCounts, err := h.tasks.CountByGroupAndStatus(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	groups := make([]*models.GroupWithProgress, len(groupsRaw))
	for i, g := range groupsRaw {
		gwp := &models.GroupWithProgress{Group: *g}
		if stats, ok := groupCounts[g.ID]; ok {
			gwp.TotalTasks = stats.Total
			gwp.CompletedTasks = stats.Completed
		}
		groups[i] = gwp
	}

	// Get tasks by group
	tasksByGroup := make(map[string][]*models.Task)
	for _, g := range groupsRaw {
		tasks, err := h.tasks.ListByGroup(ctx, g.ID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		tasksByGroup[g.ID.Hex()] = tasks
	}

	// Get scratchpad
	scratchpad, err := h.scratchpads.GetOrCreate(ctx, today)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	data := pages.BoardData{
		TasksByStatus: tasksByStatus,
		Groups:        groups,
		TasksByGroup:  tasksByGroup,
		Scratchpad:    scratchpad,
		ViewMode:      viewMode,
		DayDate:       today,
	}

	// Check if HTMX request - return fragment only
	if isHTMX(r) {
		pages.BoardFragment(data).Render(ctx, w)
		return
	}

	pages.BoardPage(data).Render(ctx, w)
}

// HandleSubtasksPage renders the subtasks view for a task
func (h *PageHandlers) HandleSubtasksPage(w http.ResponseWriter, r *http.Request) {
	taskID, err := getObjectID(r, "id")
	if err != nil {
		http.Error(w, "invalid task ID", http.StatusBadRequest)
		return
	}

	ctx := r.Context()

	// Get parent task
	parentTask, err := h.tasks.FindByID(ctx, taskID)
	if err == repo.ErrTaskNotFound {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Get subtasks
	subtasks, err := h.tasks.ListSubtasks(ctx, taskID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Group subtasks by status
	subtasksByStatus := make(map[string][]*models.Task)
	for _, status := range models.AllStatuses() {
		subtasksByStatus[status] = []*models.Task{}
	}
	for _, t := range subtasks {
		subtasksByStatus[t.Status] = append(subtasksByStatus[t.Status], t)
	}

	// Build breadcrumbs
	breadcrumbs := []pages.Breadcrumb{
		{Title: parentTask.Title, Href: "/tasks/" + taskID.Hex() + "/subtasks"},
	}

	data := pages.SubtasksData{
		ParentTask:  parentTask,
		Subtasks:    subtasksByStatus,
		Breadcrumbs: breadcrumbs,
	}

	pages.SubtasksPage(data).Render(ctx, w)
}

// HandleArchivePage renders the archive view
func (h *PageHandlers) HandleArchivePage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	dayFilter := r.URL.Query().Get("day")

	tasks, err := h.tasks.ListArchived(ctx, dayFilter)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	snapshots, err := h.snapshots.ListRecent(ctx, 30)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	data := pages.ArchiveData{
		Tasks:     tasks,
		Snapshots: snapshots,
		DayFilter: dayFilter,
	}

	pages.ArchivePage(data).Render(ctx, w)
}

// HandleTaskEditFragment returns the task edit modal content
func (h *PageHandlers) HandleTaskEditFragment(w http.ResponseWriter, r *http.Request) {
	taskID, err := getObjectID(r, "id")
	if err != nil {
		http.Error(w, "invalid task ID", http.StatusBadRequest)
		return
	}

	ctx := r.Context()

	task, err := h.tasks.FindByID(ctx, taskID)
	if err == repo.ErrTaskNotFound {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	groups, err := h.groups.ListActive(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	categories, err := h.categories.List(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	pages.TaskEditModal(task, groups, categories).Render(ctx, w)
}

// HandlePrioritiesEditFragment returns the priorities edit modal content
func (h *PageHandlers) HandlePrioritiesEditFragment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	today := time.Now().Format("2006-01-02")

	scratchpad, err := h.scratchpads.GetOrCreate(ctx, today)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	pages.PrioritiesEditModal(scratchpad).Render(ctx, w)
}

// HandleExportPreviewFragment returns the export preview modal content
func (h *PageHandlers) HandleExportPreviewFragment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	today := time.Now().Format("2006-01-02")

	markdown, err := h.board.GenerateMarkdown(ctx, today)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	pages.ExportPreviewModal(markdown, today).Render(ctx, w)
}

// HandleGroupCreateFragment returns the group create modal content
func (h *PageHandlers) HandleGroupCreateFragment(w http.ResponseWriter, r *http.Request) {
	pages.GroupCreateModal().Render(r.Context(), w)
}
