package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/nexo-tech/taskdog/internal/models"
)

// GenerateMarkdown creates a markdown export of the current board state
func (s *BoardService) GenerateMarkdown(ctx context.Context, dayDate string) (string, error) {
	var sb strings.Builder

	// Header
	sb.WriteString(fmt.Sprintf("# TaskDog: %s\n\n", dayDate))

	// Get scratchpad
	scratchpad, err := s.scratchpads.GetByDate(ctx, dayDate)
	if err != nil {
		return "", fmt.Errorf("get scratchpad: %w", err)
	}
	if scratchpad != nil && scratchpad.Content != "" {
		sb.WriteString("## Priorities\n\n")
		sb.WriteString(scratchpad.Content)
		sb.WriteString("\n\n---\n\n")
	}

	// Get all tasks
	tasks, err := s.tasks.ListActive(ctx)
	if err != nil {
		return "", fmt.Errorf("list tasks: %w", err)
	}

	// Get groups for context
	groups, err := s.groups.ListActive(ctx)
	if err != nil {
		return "", fmt.Errorf("list groups: %w", err)
	}
	groupMap := make(map[string]*models.Group)
	for _, g := range groups {
		groupMap[g.ID.Hex()] = g
	}

	// Separate completed and incomplete
	var completed, incomplete []*models.Task
	for _, t := range tasks {
		if t.Status == models.StatusDone {
			completed = append(completed, t)
		} else {
			incomplete = append(incomplete, t)
		}
	}

	// Completed section
	sb.WriteString("## Completed\n\n")
	if len(completed) == 0 {
		sb.WriteString("_No tasks completed_\n\n")
	} else {
		s.writeTaskList(&sb, completed, groupMap)
	}

	// Incomplete section
	sb.WriteString("\n## In Progress / Remaining\n\n")
	if len(incomplete) == 0 {
		sb.WriteString("_All tasks completed!_\n\n")
	} else {
		// Group by status
		byStatus := make(map[string][]*models.Task)
		for _, t := range incomplete {
			byStatus[t.Status] = append(byStatus[t.Status], t)
		}

		statusOrder := []string{
			models.StatusInProgress,
			models.StatusToday,
			models.StatusDeferred,
			models.StatusBacklog,
		}

		for _, status := range statusOrder {
			tasks := byStatus[status]
			if len(tasks) == 0 {
				continue
			}
			sb.WriteString(fmt.Sprintf("### %s\n\n", formatStatus(status)))
			s.writeTaskList(&sb, tasks, groupMap)
			sb.WriteString("\n")
		}
	}

	// Groups summary
	if len(groups) > 0 {
		sb.WriteString("\n## Groups\n\n")
		for _, g := range groups {
			groupCounts, _ := s.tasks.CountByGroupAndStatus(ctx)
			stats := groupCounts[g.ID]
			sb.WriteString(fmt.Sprintf("- **%s** (%d/%d completed)\n", g.Title, stats.Completed, stats.Total))
			if g.Description != "" {
				sb.WriteString(fmt.Sprintf("  - %s\n", g.Description))
			}
		}
	}

	return sb.String(), nil
}

func (s *BoardService) writeTaskList(sb *strings.Builder, tasks []*models.Task, groupMap map[string]*models.Group) {
	for _, t := range tasks {
		checkbox := "[ ]"
		if t.Status == models.StatusDone {
			checkbox = "[x]"
		}

		// Task line
		line := fmt.Sprintf("- %s %s", checkbox, t.Title)

		// Add priority if not P2 (default)
		if t.Priority != models.PriorityP2 && t.Priority != "" {
			line += fmt.Sprintf(" (%s)", t.Priority)
		}

		// Add category
		if t.Category != "" {
			line += fmt.Sprintf(" [%s]", t.Category)
		}

		// Add group reference
		if t.GroupID != nil {
			if group, ok := groupMap[t.GroupID.Hex()]; ok {
				line += fmt.Sprintf(" (Group: %s)", group.Title)
			}
		}

		sb.WriteString(line + "\n")

		// Add description as sub-item if present
		if t.Description != "" {
			sb.WriteString(fmt.Sprintf("  - %s\n", t.Description))
		}
	}
}

func formatStatus(status string) string {
	switch status {
	case models.StatusBacklog:
		return "Backlog"
	case models.StatusToday:
		return "Today"
	case models.StatusInProgress:
		return "In Progress"
	case models.StatusDeferred:
		return "Deferred"
	case models.StatusDone:
		return "Done"
	default:
		return status
	}
}
