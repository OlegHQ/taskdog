package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/nexo-tech/taskdog/internal/models"
	"github.com/nexo-tech/taskdog/internal/repo"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func (s *Server) callTool(ctx context.Context, name string, args json.RawMessage) (CallToolResult, error) {
	switch name {
	case "enable_toolset":
		return s.toolEnableToolset(args)
	case "search_tasks":
		return s.toolSearchTasks(ctx, args)
	case "create_task":
		return s.toolCreateTask(ctx, args)
	case "update_task":
		return s.toolUpdateTask(ctx, args)
	case "complete_task":
		return s.toolCompleteTask(ctx, args)
	case "delete_task":
		return s.toolDeleteTask(ctx, args)
	case "list_groups":
		return s.toolListGroups(ctx)
	case "create_group":
		return s.toolCreateGroup(ctx, args)
	case "get_scratchpad":
		return s.toolGetScratchpad(ctx, args)
	case "update_scratchpad":
		return s.toolUpdateScratchpad(ctx, args)
	case "get_board_summary":
		return s.toolGetBoardSummary(ctx)
	case "replan":
		return s.toolReplan(ctx)
	case "export_markdown":
		return s.toolExportMarkdown(ctx, args)
	case "list_categories":
		return s.toolListCategories(ctx)
	default:
		return CallToolResult{}, fmt.Errorf("unknown tool: %s", name)
	}
}

func (s *Server) toolEnableToolset(args json.RawMessage) (CallToolResult, error) {
	var params struct {
		Toolset string `json:"toolset"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return CallToolResult{}, err
	}

	switch params.Toolset {
	case "groups":
		s.enabledToolsets[ToolsetGroups] = true
	case "admin":
		s.enabledToolsets[ToolsetAdmin] = true
	case "all":
		s.enabledToolsets[ToolsetGroups] = true
		s.enabledToolsets[ToolsetAdmin] = true
	default:
		return CallToolResult{}, fmt.Errorf("unknown toolset: %s (valid: groups, admin, all)", params.Toolset)
	}

	// List enabled toolsets sorted for consistent output
	var enabled []string
	for ts := range s.enabledToolsets {
		enabled = append(enabled, ts)
	}
	sort.Strings(enabled)

	return CallToolResult{
		Content: []ContentItem{{
			Type: "text",
			Text: fmt.Sprintf("Toolset '%s' enabled. Active: %v. Call tools/list to see updated tools.", params.Toolset, enabled),
		}},
	}, nil
}

func (s *Server) toolSearchTasks(ctx context.Context, args json.RawMessage) (CallToolResult, error) {
	var params struct {
		Status   string `json:"status"`
		Category string `json:"category"`
		ParentID string `json:"parentId"`
		GroupID  string `json:"groupId"`
	}
	json.Unmarshal(args, &params)

	var tasks []*models.Task
	var err error

	if params.ParentID != "" {
		pid, perr := primitive.ObjectIDFromHex(params.ParentID)
		if perr != nil {
			return CallToolResult{}, fmt.Errorf("invalid parent ID")
		}
		tasks, err = s.tasks.ListSubtasks(ctx, pid)
	} else if params.GroupID != "" {
		gid, gerr := primitive.ObjectIDFromHex(params.GroupID)
		if gerr != nil {
			return CallToolResult{}, fmt.Errorf("invalid group ID")
		}
		tasks, err = s.tasks.ListByGroup(ctx, gid)
	} else if params.Status != "" {
		tasks, err = s.tasks.ListByStatus(ctx, params.Status)
	} else if params.Category != "" {
		tasks, err = s.tasks.ListByCategory(ctx, params.Category)
	} else {
		tasks, err = s.tasks.ListActive(ctx)
	}

	if err != nil {
		return CallToolResult{}, err
	}

	data, _ := json.MarshalIndent(tasks, "", "  ")
	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: string(data)}},
	}, nil
}

func (s *Server) toolCreateTask(ctx context.Context, args json.RawMessage) (CallToolResult, error) {
	var params struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Status      string `json:"status"`
		Priority    string `json:"priority"`
		Category    string `json:"category"`
		GroupID     string `json:"groupId"`
		ParentID    string `json:"parentId"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return CallToolResult{}, err
	}

	if params.Title == "" {
		return CallToolResult{}, fmt.Errorf("title is required")
	}

	task := &models.Task{
		Title:       params.Title,
		Description: params.Description,
		Status:      params.Status,
		Priority:    params.Priority,
		Category:    params.Category,
		DayDate:     time.Now().Format("2006-01-02"),
	}

	if params.GroupID != "" {
		gid, err := primitive.ObjectIDFromHex(params.GroupID)
		if err != nil {
			return CallToolResult{}, fmt.Errorf("invalid group ID")
		}
		task.GroupID = &gid
	}

	if params.ParentID != "" {
		pid, err := primitive.ObjectIDFromHex(params.ParentID)
		if err != nil {
			return CallToolResult{}, fmt.Errorf("invalid parent ID")
		}
		task.ParentID = &pid
	}

	if err := s.board.CreateTask(ctx, task); err != nil {
		return CallToolResult{}, err
	}

	data, _ := json.MarshalIndent(task, "", "  ")
	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: fmt.Sprintf("Task created:\n%s", data)}},
	}, nil
}

func (s *Server) toolUpdateTask(ctx context.Context, args json.RawMessage) (CallToolResult, error) {
	var params struct {
		ID          string  `json:"id"`
		Title       *string `json:"title"`
		Description *string `json:"description"`
		Status      *string `json:"status"`
		Priority    *string `json:"priority"`
		Category    *string `json:"category"`
		GroupID     *string `json:"groupId"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return CallToolResult{}, err
	}

	if params.ID == "" {
		return CallToolResult{}, fmt.Errorf("id is required")
	}

	id, err := primitive.ObjectIDFromHex(params.ID)
	if err != nil {
		return CallToolResult{}, fmt.Errorf("invalid task ID")
	}

	task, err := s.tasks.FindByID(ctx, id)
	if err != nil {
		return CallToolResult{}, err
	}

	if params.Title != nil {
		task.Title = *params.Title
	}
	if params.Description != nil {
		task.Description = *params.Description
	}
	if params.Status != nil {
		task.Status = *params.Status
		if *params.Status == models.StatusDone && task.CompletedAt == nil {
			now := time.Now()
			task.CompletedAt = &now
		}
	}
	if params.Priority != nil {
		task.Priority = *params.Priority
	}
	if params.Category != nil {
		task.Category = *params.Category
	}
	if params.GroupID != nil {
		if *params.GroupID == "" {
			task.GroupID = nil
		} else {
			gid, err := primitive.ObjectIDFromHex(*params.GroupID)
			if err != nil {
				return CallToolResult{}, fmt.Errorf("invalid group ID")
			}
			task.GroupID = &gid
		}
	}

	if err := s.tasks.Update(ctx, task); err != nil {
		return CallToolResult{}, err
	}

	data, _ := json.MarshalIndent(task, "", "  ")
	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: fmt.Sprintf("Task updated:\n%s", data)}},
	}, nil
}

func (s *Server) toolCompleteTask(ctx context.Context, args json.RawMessage) (CallToolResult, error) {
	var params struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return CallToolResult{}, err
	}

	id, err := primitive.ObjectIDFromHex(params.ID)
	if err != nil {
		return CallToolResult{}, fmt.Errorf("invalid task ID")
	}

	if err := s.tasks.UpdateStatus(ctx, id, models.StatusDone); err != nil {
		if err == repo.ErrTaskNotFound {
			return CallToolResult{}, fmt.Errorf("task not found")
		}
		return CallToolResult{}, err
	}

	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: fmt.Sprintf("Task %s marked as done", params.ID)}},
	}, nil
}

func (s *Server) toolDeleteTask(ctx context.Context, args json.RawMessage) (CallToolResult, error) {
	var params struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return CallToolResult{}, err
	}

	id, err := primitive.ObjectIDFromHex(params.ID)
	if err != nil {
		return CallToolResult{}, fmt.Errorf("invalid task ID")
	}

	if err := s.tasks.Delete(ctx, id); err != nil {
		if err == repo.ErrTaskNotFound {
			return CallToolResult{}, fmt.Errorf("task not found")
		}
		return CallToolResult{}, err
	}

	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: fmt.Sprintf("Task %s deleted", params.ID)}},
	}, nil
}

func (s *Server) toolListGroups(ctx context.Context) (CallToolResult, error) {
	groups, err := s.groups.ListActive(ctx)
	if err != nil {
		return CallToolResult{}, err
	}

	groupCounts, err := s.tasks.CountByGroupAndStatus(ctx)
	if err != nil {
		return CallToolResult{}, err
	}

	result := make([]*models.GroupWithProgress, len(groups))
	for i, g := range groups {
		gwp := &models.GroupWithProgress{Group: *g}
		if stats, ok := groupCounts[g.ID]; ok {
			gwp.TotalTasks = stats.Total
			gwp.CompletedTasks = stats.Completed
		}
		result[i] = gwp
	}

	data, _ := json.MarshalIndent(result, "", "  ")
	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: string(data)}},
	}, nil
}

func (s *Server) toolCreateGroup(ctx context.Context, args json.RawMessage) (CallToolResult, error) {
	var params struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Priority    string `json:"priority"`
		Category    string `json:"category"`
		Color       string `json:"color"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return CallToolResult{}, err
	}

	if params.Title == "" {
		return CallToolResult{}, fmt.Errorf("title is required")
	}

	group := &models.Group{
		Title:       params.Title,
		Description: params.Description,
		Priority:    params.Priority,
		Category:    params.Category,
		Color:       params.Color,
	}

	if err := s.board.CreateGroup(ctx, group); err != nil {
		return CallToolResult{}, err
	}

	data, _ := json.MarshalIndent(group, "", "  ")
	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: fmt.Sprintf("Group created:\n%s", data)}},
	}, nil
}

func (s *Server) toolGetScratchpad(ctx context.Context, args json.RawMessage) (CallToolResult, error) {
	var params struct {
		Day string `json:"day"`
	}
	json.Unmarshal(args, &params)

	day := params.Day
	if day == "" {
		day = time.Now().Format("2006-01-02")
	}

	scratchpad, err := s.scratchpads.GetOrCreate(ctx, day)
	if err != nil {
		return CallToolResult{}, err
	}

	data, _ := json.MarshalIndent(scratchpad, "", "  ")
	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: string(data)}},
	}, nil
}

func (s *Server) toolUpdateScratchpad(ctx context.Context, args json.RawMessage) (CallToolResult, error) {
	var params struct {
		Content string `json:"content"`
		Day     string `json:"day"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return CallToolResult{}, err
	}

	day := params.Day
	if day == "" {
		day = time.Now().Format("2006-01-02")
	}

	if err := s.scratchpads.Update(ctx, day, params.Content, models.UpdatedByAI); err != nil {
		return CallToolResult{}, err
	}

	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: fmt.Sprintf("Scratchpad updated for %s", day)}},
	}, nil
}

func (s *Server) toolGetBoardSummary(ctx context.Context) (CallToolResult, error) {
	summary, err := s.board.GetBoardSummary(ctx)
	if err != nil {
		return CallToolResult{}, err
	}

	data, _ := json.MarshalIndent(summary, "", "  ")
	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: string(data)}},
	}, nil
}

func (s *Server) toolReplan(ctx context.Context) (CallToolResult, error) {
	result, err := s.board.Replan(ctx)
	if err != nil {
		return CallToolResult{}, err
	}

	data, _ := json.MarshalIndent(result, "", "  ")
	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: fmt.Sprintf("Replan completed:\n%s", data)}},
	}, nil
}

func (s *Server) toolExportMarkdown(ctx context.Context, args json.RawMessage) (CallToolResult, error) {
	var params struct {
		Day string `json:"day"`
	}
	json.Unmarshal(args, &params)

	day := params.Day
	if day == "" {
		day = time.Now().Format("2006-01-02")
	}

	markdown, err := s.board.GenerateMarkdown(ctx, day)
	if err != nil {
		return CallToolResult{}, err
	}

	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: markdown}},
	}, nil
}

func (s *Server) toolListCategories(ctx context.Context) (CallToolResult, error) {
	categories, err := s.categories.List(ctx)
	if err != nil {
		return CallToolResult{}, err
	}

	data, _ := json.MarshalIndent(categories, "", "  ")
	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: string(data)}},
	}, nil
}
