package service

import (
	"context"
	"fmt"
	"time"

	"github.com/nexo-tech/taskdog/internal/models"
	"github.com/nexo-tech/taskdog/internal/repo"
)

// BoardService handles board-level operations like replan
type BoardService struct {
	tasks       *repo.TaskRepo
	groups      *repo.GroupRepo
	scratchpads *repo.ScratchpadRepo
	snapshots   *repo.SnapshotRepo
	categories  *repo.CategoryRepo
}

// NewBoardService creates a new board service
func NewBoardService(
	tasks *repo.TaskRepo,
	groups *repo.GroupRepo,
	scratchpads *repo.ScratchpadRepo,
	snapshots *repo.SnapshotRepo,
	categories *repo.CategoryRepo,
) *BoardService {
	return &BoardService{
		tasks:       tasks,
		groups:      groups,
		scratchpads: scratchpads,
		snapshots:   snapshots,
		categories:  categories,
	}
}

// BoardSummary contains counts and stats for the board
type BoardSummary struct {
	TasksByStatus map[string]int64
	TotalTasks    int64
	Groups        []*models.GroupWithProgress
	Categories    []*models.Category
	DayDate       string
}

// GetBoardSummary returns current board statistics
func (s *BoardService) GetBoardSummary(ctx context.Context) (*BoardSummary, error) {
	counts, err := s.tasks.CountByStatus(ctx)
	if err != nil {
		return nil, fmt.Errorf("count by status: %w", err)
	}

	var total int64
	for _, count := range counts {
		total += count
	}

	// Get groups with progress
	groups, err := s.groups.ListActive(ctx)
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}

	groupCounts, err := s.tasks.CountByGroupAndStatus(ctx)
	if err != nil {
		return nil, fmt.Errorf("count by group: %w", err)
	}

	groupsWithProgress := make([]*models.GroupWithProgress, len(groups))
	for i, g := range groups {
		gwp := &models.GroupWithProgress{Group: *g}
		if stats, ok := groupCounts[g.ID]; ok {
			gwp.TotalTasks = stats.Total
			gwp.CompletedTasks = stats.Completed
		}
		groupsWithProgress[i] = gwp
	}

	categories, err := s.categories.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}

	return &BoardSummary{
		TasksByStatus: counts,
		TotalTasks:    total,
		Groups:        groupsWithProgress,
		Categories:    categories,
		DayDate:       time.Now().Format("2006-01-02"),
	}, nil
}

// ReplanResult contains the results of a replan operation
type ReplanResult struct {
	ArchivedTasks    int64
	CarriedOverTasks int64
	SnapshotCreated  bool
	NewDayDate       string
}

// Replan archives completed tasks, creates a snapshot, and prepares for a new day
func (s *BoardService) Replan(ctx context.Context) (*ReplanResult, error) {
	today := time.Now().Format("2006-01-02")
	result := &ReplanResult{NewDayDate: today}

	// 1. Generate and save snapshot of current state
	markdown, err := s.GenerateMarkdown(ctx, today)
	if err != nil {
		return nil, fmt.Errorf("generate markdown: %w", err)
	}

	snapshot := &models.DaySnapshot{
		DayDate:  today,
		Markdown: markdown,
	}
	if err := s.snapshots.Insert(ctx, snapshot); err != nil {
		return nil, fmt.Errorf("insert snapshot: %w", err)
	}
	result.SnapshotCreated = true

	// 2. Archive completed tasks
	archived, err := s.tasks.ArchiveCompleted(ctx)
	if err != nil {
		return nil, fmt.Errorf("archive completed: %w", err)
	}
	result.ArchivedTasks = archived

	// 3. Update day_date for incomplete tasks to new day
	carried, err := s.tasks.UpdateDayDate(ctx, today)
	if err != nil {
		return nil, fmt.Errorf("update day date: %w", err)
	}
	result.CarriedOverTasks = carried

	// 4. Create new scratchpad for today (if not exists)
	_, err = s.scratchpads.GetOrCreate(ctx, today)
	if err != nil {
		return nil, fmt.Errorf("create scratchpad: %w", err)
	}

	return result, nil
}

// GetTasksGroupedByStatus returns all active tasks grouped by status
func (s *BoardService) GetTasksGroupedByStatus(ctx context.Context) (map[string][]*models.Task, error) {
	tasks, err := s.tasks.ListActive(ctx)
	if err != nil {
		return nil, fmt.Errorf("list active tasks: %w", err)
	}

	grouped := make(map[string][]*models.Task)
	for _, status := range models.AllStatuses() {
		grouped[status] = []*models.Task{}
	}

	for _, t := range tasks {
		grouped[t.Status] = append(grouped[t.Status], t)
	}

	return grouped, nil
}

// CreateTask creates a new task and auto-creates category if needed
func (s *BoardService) CreateTask(ctx context.Context, task *models.Task) error {
	// Auto-create category if specified
	if task.Category != "" {
		_, err := s.categories.GetOrCreate(ctx, task.Category)
		if err != nil {
			return fmt.Errorf("get or create category: %w", err)
		}
	}

	// Set defaults
	if task.Status == "" {
		task.Status = models.StatusBacklog
	}
	if task.Priority == "" {
		task.Priority = models.PriorityP2
	}
	if task.DayDate == "" {
		task.DayDate = time.Now().Format("2006-01-02")
	}

	if err := s.tasks.Insert(ctx, task); err != nil {
		return fmt.Errorf("insert task: %w", err)
	}

	// Update parent's has_subtasks flag if this is a subtask
	if task.ParentID != nil {
		if err := s.tasks.SetHasSubtasks(ctx, *task.ParentID, true); err != nil {
			return fmt.Errorf("set has_subtasks: %w", err)
		}
	}

	return nil
}

// CreateGroup creates a new group and auto-creates category if needed
func (s *BoardService) CreateGroup(ctx context.Context, group *models.Group) error {
	if group.Category != "" {
		_, err := s.categories.GetOrCreate(ctx, group.Category)
		if err != nil {
			return fmt.Errorf("get or create category: %w", err)
		}
	}

	if group.Priority == "" {
		group.Priority = models.PriorityP2
	}

	return s.groups.Insert(ctx, group)
}
