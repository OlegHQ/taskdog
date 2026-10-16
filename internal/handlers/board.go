package handlers

import (
	"net/http"
	"time"

	"github.com/nexo-tech/taskdog/internal/repo"
	"github.com/nexo-tech/taskdog/internal/service"
)

type BoardHandlers struct {
	board       *service.BoardService
	scratchpads *repo.ScratchpadRepo
	snapshots   *repo.SnapshotRepo
	categories  *repo.CategoryRepo
}

func NewBoardHandlers(
	board *service.BoardService,
	scratchpads *repo.ScratchpadRepo,
	snapshots *repo.SnapshotRepo,
	categories *repo.CategoryRepo,
) *BoardHandlers {
	return &BoardHandlers{
		board:       board,
		scratchpads: scratchpads,
		snapshots:   snapshots,
		categories:  categories,
	}
}

// HandleGetBoardSummary returns board statistics
// GET /api/board/summary
func (h *BoardHandlers) HandleGetBoardSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := h.board.GetBoardSummary(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, summary)
}

// HandleReplan triggers the replan operation
// POST /api/board/replan
func (h *BoardHandlers) HandleReplan(w http.ResponseWriter, r *http.Request) {
	result, err := h.board.Replan(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, result)
}

// HandleExportMarkdown exports the current board state as markdown
// GET /api/board/export
func (h *BoardHandlers) HandleExportMarkdown(w http.ResponseWriter, r *http.Request) {
	dayDate := r.URL.Query().Get("day")
	if dayDate == "" {
		dayDate = time.Now().Format("2006-01-02")
	}

	markdown, err := h.board.GenerateMarkdown(r.Context(), dayDate)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/markdown")
	w.Header().Set("Content-Disposition", "attachment; filename=\"taskdog-"+dayDate+".md\"")
	w.Write([]byte(markdown))
}

// HandleGetScratchpad returns today's scratchpad
// GET /api/board/scratchpad
func (h *BoardHandlers) HandleGetScratchpad(w http.ResponseWriter, r *http.Request) {
	dayDate := r.URL.Query().Get("day")
	if dayDate == "" {
		dayDate = time.Now().Format("2006-01-02")
	}

	scratchpad, err := h.scratchpads.GetOrCreate(r.Context(), dayDate)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, scratchpad)
}

// HandleUpdateScratchpad updates the scratchpad content
// PUT /api/board/scratchpad
// Accepts both JSON and form data (for HTMX forms)
func (h *BoardHandlers) HandleUpdateScratchpad(w http.ResponseWriter, r *http.Request) {
	dayDate := r.URL.Query().Get("day")
	if dayDate == "" {
		dayDate = time.Now().Format("2006-01-02")
	}

	var req struct {
		Content   string `json:"content"`
		UpdatedBy string `json:"updatedBy"`
	}
	if err := decodeRequest(r, &req); err != nil {
		http.Error(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}

	updatedBy := req.UpdatedBy
	if updatedBy == "" {
		updatedBy = "user"
	}

	if err := h.scratchpads.Update(r.Context(), dayDate, req.Content, updatedBy); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// HandleListSnapshots returns recent snapshots
// GET /api/board/snapshots
func (h *BoardHandlers) HandleListSnapshots(w http.ResponseWriter, r *http.Request) {
	snapshots, err := h.snapshots.ListRecent(r.Context(), 30)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, snapshots)
}

// HandleGetSnapshot returns a specific snapshot
// GET /api/board/snapshots/{day}
func (h *BoardHandlers) HandleGetSnapshot(w http.ResponseWriter, r *http.Request) {
	dayDate := r.PathValue("day")
	if dayDate == "" {
		http.Error(w, "day is required", http.StatusBadRequest)
		return
	}

	snapshot, err := h.snapshots.GetByDate(r.Context(), dayDate)
	if err == repo.ErrSnapshotNotFound {
		http.Error(w, "snapshot not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, snapshot)
}

// HandleListCategories returns all categories
// GET /api/categories
func (h *BoardHandlers) HandleListCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := h.categories.List(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, categories)
}
