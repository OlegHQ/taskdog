package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/nexo-tech/taskdog/internal/models"
	"github.com/nexo-tech/taskdog/internal/taskdogctl/config"
	"github.com/nexo-tech/taskdog/internal/taskdogctl/cred"
	"github.com/nexo-tech/taskdog/internal/taskdogctl/mcp"
	"github.com/nexo-tech/taskdog/internal/taskdogctl/output"
	"github.com/nexo-tech/taskdog/internal/taskdogctl/types"
)

type globalOptions struct {
	server     string
	jsonOutput bool
	timeout    time.Duration
	token      string
	tokenStdin bool
}

func Run(args []string) int {
	cfg, _ := config.Load()

	g := globalOptions{}
	global := flag.NewFlagSet("taskdogctl", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	global.StringVar(&g.server, "server", cfg.Server, "TaskDog server base URL")
	global.BoolVar(&g.jsonOutput, "json", false, "Emit JSON output")
	global.DurationVar(&g.timeout, "timeout", 10*time.Second, "Request timeout")
	global.StringVar(&g.token, "token", "", "Bearer token override (discouraged)")
	global.BoolVar(&g.tokenStdin, "token-stdin", false, "Read Bearer token from stdin")

	if err := global.Parse(args); err != nil {
		printUsage(os.Stderr)
		return 2
	}

	rest := global.Args()
	if len(rest) == 0 {
		printUsage(os.Stdout)
		return 2
	}

	server, err := normalizeServer(g.server)
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid --server:", err)
		return 2
	}

	printer := &output.Printer{JSON: g.jsonOutput, Out: os.Stdout}
	ctx := context.Background()

	cmd := rest[0]
	sub := rest[1:]

	switch cmd {
	case "auth":
		return runAuth(ctx, printer, server, sub)
	case "config":
		return runConfig(ctx, printer, sub)
	case "tasks":
		return runTasks(ctx, printer, server, g, sub)
	case "groups":
		return runGroups(ctx, printer, server, g, sub)
	case "board":
		return runBoard(ctx, printer, server, g, sub)
	case "admin":
		return runAdmin(ctx, printer, server, g, sub)
	case "help", "--help", "-h":
		printUsage(os.Stdout)
		return 0
	default:
		fmt.Fprintln(os.Stderr, "unknown command:", cmd)
		printUsage(os.Stderr)
		return 2
	}
}

func normalizeServer(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Host == "" {
		return "", fmt.Errorf("missing host")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String(), nil
}

func resolveToken(server string, g globalOptions) (string, string, error) {
	if strings.TrimSpace(g.token) != "" {
		return strings.TrimSpace(g.token), "flag", nil
	}
	if g.tokenStdin {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", "", err
		}
		t := strings.TrimSpace(string(b))
		if t == "" {
			return "", "", fmt.Errorf("empty token from stdin")
		}
		return t, "stdin", nil
	}
	if t := cred.TokenFromEnv(); t != "" {
		return t, "env", nil
	}

	t, err := cred.Get(server)
	if err == nil {
		t = strings.TrimSpace(t)
		if t != "" {
			return t, "keyring", nil
		}
	}
	if err != nil {
		return "", "", err
	}
	return "", "", fmt.Errorf("no token")
}

func newClient(server string, g globalOptions) (*mcp.Client, string, error) {
	token, source, err := resolveToken(server, g)
	if err != nil {
		return nil, "", err
	}
	return &mcp.Client{ServerURL: server, Token: token, Timeout: g.timeout}, source, nil
}

func extractJSON(text string, dst any) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	idxObj := strings.IndexByte(text, '{')
	idxArr := strings.IndexByte(text, '[')
	idx := -1
	if idxObj >= 0 && idxArr >= 0 {
		if idxObj < idxArr {
			idx = idxObj
		} else {
			idx = idxArr
		}
	} else if idxObj >= 0 {
		idx = idxObj
	} else if idxArr >= 0 {
		idx = idxArr
	}
	if idx < 0 {
		return false
	}
	payload := strings.TrimSpace(text[idx:])
	if payload == "" {
		return false
	}
	if err := json.Unmarshal([]byte(payload), dst); err != nil {
		return false
	}
	return true
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "taskdogctl - TaskDog CLI (MCP client)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  taskdogctl [global flags] <command> <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Global flags:")
	fmt.Fprintln(w, "  --server URL        Default: http://localhost:1479")
	fmt.Fprintln(w, "  --json              Emit JSON output")
	fmt.Fprintln(w, "  --timeout DURATION  Default: 10s")
	fmt.Fprintln(w, "  --token TOKEN       Bearer token override")
	fmt.Fprintln(w, "  --token-stdin       Read Bearer token from stdin")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  auth   login|status|logout")
	fmt.Fprintln(w, "  config get|set")
	fmt.Fprintln(w, "  tasks  list|create|update|complete")
	fmt.Fprintln(w, "  groups list|create")
	fmt.Fprintln(w, "  board  summary|scratchpad")
	fmt.Fprintln(w, "  admin  replan|export|delete-task|categories")
}

func authRequired(printer *output.Printer, server string, err error) int {
	_ = printer.Print(output.Response{
		OK:      false,
		Summary: "Authentication required",
		Context: map[string]any{"server": server, "endpoint": "/mcp"},
		NextSteps: []output.NextStep{{
			Cmd: "taskdogctl auth login --token-stdin",
			Why: "Store an API token securely",
		}},
	}, []string{err.Error()}, "")
	return 1
}

// --- auth ---

func runAuth(ctx context.Context, printer *output.Printer, server string, args []string) int {
	if len(args) == 0 {
		printUsage(os.Stderr)
		return 2
	}
	sub := args[0]
	switch sub {
	case "login":
		fs := flag.NewFlagSet("auth login", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		token := fs.String("token", "", "Bearer token")
		tokenStdin := fs.Bool("token-stdin", false, "Read token from stdin")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}

		var t string
		if strings.TrimSpace(*token) != "" {
			t = strings.TrimSpace(*token)
		} else if *tokenStdin {
			b, err := io.ReadAll(os.Stdin)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			t = strings.TrimSpace(string(b))
		}
		if t == "" {
			_ = printer.Print(output.Response{
				OK:      false,
				Summary: "Missing token",
				Context: map[string]any{"server": server},
				NextSteps: []output.NextStep{{
					Cmd: "taskdogctl auth login --token-stdin",
					Why: "Provide token securely",
				}},
			}, nil, "")
			return 2
		}

		if err := cred.Set(server, t); err != nil {
			_ = printer.Print(output.Response{
				OK:      false,
				Summary: "Failed to save token",
				Context: map[string]any{"server": server},
				NextSteps: []output.NextStep{{
					Cmd: "export TASKDOG_TOKEN=...",
					Why: "Fallback when keyring unavailable",
				}},
			}, []string{err.Error()}, "")
			return 1
		}

		_ = printer.Print(output.Response{
			OK:      true,
			Summary: "Token saved",
			Context: map[string]any{"server": server, "auth": "keyring"},
			NextSteps: []output.NextStep{{
				Cmd: "taskdogctl board summary",
				Why: "Verify MCP connectivity",
			}},
		}, []string{"token stored in OS keyring"}, "")
		return 0

	case "status":
		// Show source without printing token.
		if env := cred.TokenFromEnv(); env != "" {
			_ = printer.Print(output.Response{
				OK:        true,
				Summary:   "Token available",
				Context:   map[string]any{"server": server},
				NextSteps: []output.NextStep{{Cmd: "taskdogctl board summary", Why: "Try an MCP call"}},
			}, []string{"source=env"}, "")
			return 0
		}

		_, err := cred.Get(server)
		if err == nil {
			_ = printer.Print(output.Response{
				OK:        true,
				Summary:   "Token available",
				Context:   map[string]any{"server": server},
				NextSteps: []output.NextStep{{Cmd: "taskdogctl board summary", Why: "Try an MCP call"}},
			}, []string{"source=keyring"}, "")
			return 0
		}

		_ = printer.Print(output.Response{
			OK:        false,
			Summary:   "Token not found",
			Context:   map[string]any{"server": server},
			NextSteps: []output.NextStep{{Cmd: "taskdogctl auth login --token-stdin", Why: "Store token"}},
		}, []string{err.Error()}, "")
		return 1

	case "logout":
		if err := cred.Delete(server); err != nil {
			if errors.Is(err, cred.ErrNotFound) {
				_ = printer.Print(output.Response{OK: true, Summary: "Token already removed", Context: map[string]any{"server": server}}, []string{"source=none"}, "")
				return 0
			}
			_ = printer.Print(output.Response{OK: false, Summary: "Failed to delete token", Context: map[string]any{"server": server}}, []string{err.Error()}, "")
			return 1
		}
		_ = printer.Print(output.Response{OK: true, Summary: "Token removed", Context: map[string]any{"server": server}, NextSteps: []output.NextStep{{Cmd: "taskdogctl auth login --token-stdin", Why: "Re-authenticate"}}}, []string{"token deleted from keyring"}, "")
		return 0

	default:
		fmt.Fprintln(os.Stderr, "unknown auth subcommand:", sub)
		return 2
	}
}

// --- config ---

func runConfig(ctx context.Context, printer *output.Printer, args []string) int {
	if len(args) == 0 {
		return 2
	}
	sub := args[0]
	switch sub {
	case "get":
		cfg, err := config.Load()
		if err != nil {
			_ = printer.Print(output.Response{OK: false, Summary: "Failed to load config"}, []string{err.Error()}, "")
			return 1
		}
		_ = printer.Print(output.Response{OK: true, Summary: "Config", Result: cfg}, []string{"server=" + cfg.Server}, "")
		return 0

	case "set":
		fs := flag.NewFlagSet("config set", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		newServer := fs.String("server", "", "TaskDog server base URL")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		if strings.TrimSpace(*newServer) == "" {
			return 2
		}
		norm, err := normalizeServer(*newServer)
		if err != nil {
			_ = printer.Print(output.Response{OK: false, Summary: "Invalid server"}, []string{err.Error()}, "")
			return 2
		}
		if err := config.Save(config.Config{Server: norm}); err != nil {
			_ = printer.Print(output.Response{OK: false, Summary: "Failed to save config"}, []string{err.Error()}, "")
			return 1
		}
		_ = printer.Print(output.Response{OK: true, Summary: "Config updated", Context: map[string]any{"server": norm}, NextSteps: []output.NextStep{{Cmd: "taskdogctl auth status", Why: "Verify token"}}}, []string{"server=" + norm}, "")
		return 0

	default:
		return 2
	}
}

// --- tasks ---

func runTasks(ctx context.Context, printer *output.Printer, server string, g globalOptions, args []string) int {
	if len(args) == 0 {
		return 2
	}
	client, source, err := newClient(server, g)
	if err != nil {
		return authRequired(printer, server, err)
	}

	sub := args[0]
	switch sub {
	case "list":
		fs := flag.NewFlagSet("tasks list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		status := fs.String("status", "", "Filter by status")
		category := fs.String("category", "", "Filter by category")
		parentID := fs.String("parent-id", "", "List subtasks")
		groupID := fs.String("group-id", "", "Filter by group")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}

		toolArgs := map[string]any{}
		if *status != "" {
			toolArgs["status"] = *status
		}
		if *category != "" {
			toolArgs["category"] = *category
		}
		if *parentID != "" {
			toolArgs["parentId"] = *parentID
		}
		if *groupID != "" {
			toolArgs["groupId"] = *groupID
		}

		res, err := client.CallTool(ctx, "search_tasks", toolArgs)
		if err != nil {
			_ = printer.Print(output.Response{OK: false, Summary: "Failed to list tasks", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
			return 1
		}

		text := mcp.ToolText(res)
		var tasks []*models.Task
		if !extractJSON(text, &tasks) {
			_ = printer.Print(output.Response{OK: true, Summary: "Tasks", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{"count=unknown"}, text)
			return 0
		}

		lines := []string{fmt.Sprintf("count=%d", len(tasks))}
		for _, t := range tasks {
			lines = append(lines, fmt.Sprintf("%s [%s] %s", t.ID.Hex(), t.Status, t.Title))
		}
		_ = printer.Print(output.Response{
			OK:      true,
			Summary: "Tasks",
			Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source},
			Result:  map[string]any{"tasks": tasks},
			NextSteps: []output.NextStep{{
				Cmd: "taskdogctl tasks create --title \"...\"",
				Why: "Create a new task",
			}},
		}, lines, "")
		return 0

	case "create":
		fs := flag.NewFlagSet("tasks create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		title := fs.String("title", "", "Task title")
		description := fs.String("description", "", "Task description")
		status := fs.String("status", "", "Task status")
		priority := fs.String("priority", "", "Task priority")
		category := fs.String("category", "", "Task category")
		groupID := fs.String("group-id", "", "Group ID")
		parentID := fs.String("parent-id", "", "Parent task ID")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		if strings.TrimSpace(*title) == "" {
			_ = printer.Print(output.Response{OK: false, Summary: "Missing required --title"}, nil, "")
			return 2
		}

		toolArgs := map[string]any{"title": *title}
		if *description != "" {
			toolArgs["description"] = *description
		}
		if *status != "" {
			toolArgs["status"] = *status
		}
		if *priority != "" {
			toolArgs["priority"] = *priority
		}
		if *category != "" {
			toolArgs["category"] = *category
		}
		if *groupID != "" {
			toolArgs["groupId"] = *groupID
		}
		if *parentID != "" {
			toolArgs["parentId"] = *parentID
		}

		res, err := client.CallTool(ctx, "create_task", toolArgs)
		if err != nil {
			_ = printer.Print(output.Response{OK: false, Summary: "Failed to create task", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
			return 1
		}

		text := mcp.ToolText(res)
		var task models.Task
		if !extractJSON(text, &task) {
			_ = printer.Print(output.Response{OK: true, Summary: "Task created", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{"title=" + *title}, text)
			return 0
		}

		lines := []string{"id=" + task.ID.Hex(), "title=" + task.Title, "status=" + task.Status, "priority=" + task.Priority}
		_ = printer.Print(output.Response{
			OK:      true,
			Summary: "Task created",
			Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source},
			Result:  map[string]any{"task": task},
			NextSteps: []output.NextStep{{
				Cmd: "taskdogctl tasks update --id " + task.ID.Hex() + " --status in_progress",
				Why: "Start work",
			}, {
				Cmd: "taskdogctl tasks list --status today",
				Why: "Verify on board",
			}},
		}, lines, "")
		return 0

	case "update":
		fs := flag.NewFlagSet("tasks update", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		id := fs.String("id", "", "Task ID")
		title := fs.String("title", "", "New title")
		description := fs.String("description", "", "New description")
		status := fs.String("status", "", "New status")
		priority := fs.String("priority", "", "New priority")
		category := fs.String("category", "", "New category")
		groupID := fs.String("group-id", "", "New group ID")
		clearGroup := fs.Bool("clear-group", false, "Clear group")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		if strings.TrimSpace(*id) == "" {
			return 2
		}

		toolArgs := map[string]any{"id": *id}
		if *title != "" {
			toolArgs["title"] = *title
		}
		if *description != "" {
			toolArgs["description"] = *description
		}
		if *status != "" {
			toolArgs["status"] = *status
		}
		if *priority != "" {
			toolArgs["priority"] = *priority
		}
		if *category != "" {
			toolArgs["category"] = *category
		}
		if *clearGroup {
			toolArgs["groupId"] = ""
		} else if *groupID != "" {
			toolArgs["groupId"] = *groupID
		}

		res, err := client.CallTool(ctx, "update_task", toolArgs)
		if err != nil {
			_ = printer.Print(output.Response{OK: false, Summary: "Failed to update task", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
			return 1
		}

		text := mcp.ToolText(res)
		var task models.Task
		_ = extractJSON(text, &task)

		lines := []string{"id=" + *id}
		if task.ID.Hex() != "000000000000000000000000" {
			lines = append(lines, "title="+task.Title, "status="+task.Status)
		}
		_ = printer.Print(output.Response{
			OK:      true,
			Summary: "Task updated",
			Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source},
			Result:  map[string]any{"task": task},
			NextSteps: []output.NextStep{{
				Cmd: "taskdogctl tasks list --status today",
				Why: "Review today",
			}},
		}, lines, "")
		return 0

	case "complete":
		fs := flag.NewFlagSet("tasks complete", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		id := fs.String("id", "", "Task ID")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		if strings.TrimSpace(*id) == "" {
			return 2
		}

		res, err := client.CallTool(ctx, "complete_task", map[string]any{"id": *id})
		if err != nil {
			_ = printer.Print(output.Response{OK: false, Summary: "Failed to complete task", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
			return 1
		}

		text := mcp.ToolText(res)
		_ = printer.Print(output.Response{
			OK:      true,
			Summary: "Task completed",
			Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source},
			Result:  map[string]any{"message": text},
			NextSteps: []output.NextStep{{
				Cmd: "taskdogctl board summary",
				Why: "Check progress",
			}},
		}, []string{"id=" + *id}, "")
		return 0

	default:
		return 2
	}
}

// --- groups ---

func runGroups(ctx context.Context, printer *output.Printer, server string, g globalOptions, args []string) int {
	if len(args) == 0 {
		return 2
	}
	client, source, err := newClient(server, g)
	if err != nil {
		return authRequired(printer, server, err)
	}

	// auto-enable groups toolset
	if _, err := client.CallTool(ctx, "enable_toolset", map[string]any{"toolset": "groups"}); err != nil {
		_ = printer.Print(output.Response{OK: false, Summary: "Failed to enable groups toolset", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
		return 1
	}

	sub := args[0]
	switch sub {
	case "list":
		res, err := client.CallTool(ctx, "list_groups", map[string]any{})
		if err != nil {
			_ = printer.Print(output.Response{OK: false, Summary: "Failed to list groups", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
			return 1
		}
		text := mcp.ToolText(res)
		var groups []*models.GroupWithProgress
		_ = extractJSON(text, &groups)

		lines := []string{fmt.Sprintf("count=%d", len(groups))}
		for _, gr := range groups {
			lines = append(lines, fmt.Sprintf("%s %s (%d/%d)", gr.ID.Hex(), gr.Title, gr.CompletedTasks, gr.TotalTasks))
		}

		_ = printer.Print(output.Response{OK: true, Summary: "Groups", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}, Result: map[string]any{"groups": groups}, NextSteps: []output.NextStep{{Cmd: "taskdogctl groups create --title \"...\"", Why: "Create a group"}}}, lines, "")
		return 0

	case "create":
		fs := flag.NewFlagSet("groups create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		title := fs.String("title", "", "Group title")
		description := fs.String("description", "", "Description")
		priority := fs.String("priority", "", "Priority")
		category := fs.String("category", "", "Category")
		color := fs.String("color", "", "Color")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		if strings.TrimSpace(*title) == "" {
			return 2
		}

		toolArgs := map[string]any{"title": *title}
		if *description != "" {
			toolArgs["description"] = *description
		}
		if *priority != "" {
			toolArgs["priority"] = *priority
		}
		if *category != "" {
			toolArgs["category"] = *category
		}
		if *color != "" {
			toolArgs["color"] = *color
		}

		res, err := client.CallTool(ctx, "create_group", toolArgs)
		if err != nil {
			_ = printer.Print(output.Response{OK: false, Summary: "Failed to create group", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
			return 1
		}

		text := mcp.ToolText(res)
		var group models.Group
		_ = extractJSON(text, &group)

		lines := []string{"title=" + *title}
		if group.ID.Hex() != "000000000000000000000000" {
			lines = append(lines, "id="+group.ID.Hex())
		}

		_ = printer.Print(output.Response{OK: true, Summary: "Group created", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}, Result: map[string]any{"group": group}, NextSteps: []output.NextStep{{Cmd: "taskdogctl groups list", Why: "Review groups"}}}, lines, "")
		return 0

	default:
		return 2
	}
}

// --- board ---

func runBoard(ctx context.Context, printer *output.Printer, server string, g globalOptions, args []string) int {
	if len(args) == 0 {
		return 2
	}
	client, source, err := newClient(server, g)
	if err != nil {
		return authRequired(printer, server, err)
	}

	sub := args[0]
	switch sub {
	case "summary":
		res, err := client.CallTool(ctx, "get_board_summary", map[string]any{})
		if err != nil {
			_ = printer.Print(output.Response{OK: false, Summary: "Failed to get board summary", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
			return 1
		}
		text := mcp.ToolText(res)
		var summary types.BoardSummary
		_ = extractJSON(text, &summary)

		lines := []string{fmt.Sprintf("day=%s", summary.DayDate), fmt.Sprintf("total=%d", summary.TotalTasks)}
		for st, c := range summary.TasksByStatus {
			lines = append(lines, fmt.Sprintf("%s=%d", st, c))
		}

		_ = printer.Print(output.Response{OK: true, Summary: "Board summary", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}, Result: map[string]any{"summary": summary}, NextSteps: []output.NextStep{{Cmd: "taskdogctl tasks list --status today", Why: "Inspect today"}}}, lines, "")
		return 0

	case "scratchpad":
		if len(args) < 2 {
			return 2
		}
		action := args[1]
		switch action {
		case "get":
			fs := flag.NewFlagSet("board scratchpad get", flag.ContinueOnError)
			fs.SetOutput(io.Discard)
			day := fs.String("day", "", "YYYY-MM-DD")
			if err := fs.Parse(args[2:]); err != nil {
				return 2
			}

			toolArgs := map[string]any{}
			if *day != "" {
				toolArgs["day"] = *day
			}

			res, err := client.CallTool(ctx, "get_scratchpad", toolArgs)
			if err != nil {
				_ = printer.Print(output.Response{OK: false, Summary: "Failed to get scratchpad", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
				return 1
			}

			text := mcp.ToolText(res)
			var sp models.Scratchpad
			_ = extractJSON(text, &sp)
			lines := []string{"day=" + sp.DayDate, "updatedBy=" + sp.UpdatedBy, fmt.Sprintf("bytes=%d", len(sp.Content))}
			_ = printer.Print(output.Response{OK: true, Summary: "Scratchpad", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}, Result: map[string]any{"scratchpad": sp}, NextSteps: []output.NextStep{{Cmd: "taskdogctl board scratchpad set --content '...'", Why: "Update scratchpad"}}}, lines, "")
			return 0

		case "set":
			fs := flag.NewFlagSet("board scratchpad set", flag.ContinueOnError)
			fs.SetOutput(io.Discard)
			day := fs.String("day", "", "YYYY-MM-DD")
			content := fs.String("content", "", "Markdown content")
			if err := fs.Parse(args[2:]); err != nil {
				return 2
			}
			if *content == "" {
				return 2
			}

			toolArgs := map[string]any{"content": *content}
			if *day != "" {
				toolArgs["day"] = *day
			}

			res, err := client.CallTool(ctx, "update_scratchpad", toolArgs)
			if err != nil {
				_ = printer.Print(output.Response{OK: false, Summary: "Failed to update scratchpad", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
				return 1
			}

			text := mcp.ToolText(res)
			lines := []string{fmt.Sprintf("bytes=%d", len(*content))}
			_ = printer.Print(output.Response{OK: true, Summary: "Scratchpad updated", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}, Result: map[string]any{"message": text}, NextSteps: []output.NextStep{{Cmd: "taskdogctl board scratchpad get", Why: "Verify content"}}}, lines, "")
			return 0

		default:
			return 2
		}
	default:
		return 2
	}
}

// --- admin ---

func runAdmin(ctx context.Context, printer *output.Printer, server string, g globalOptions, args []string) int {
	if len(args) == 0 {
		return 2
	}
	client, source, err := newClient(server, g)
	if err != nil {
		return authRequired(printer, server, err)
	}

	// auto-enable admin toolset
	if _, err := client.CallTool(ctx, "enable_toolset", map[string]any{"toolset": "admin"}); err != nil {
		_ = printer.Print(output.Response{OK: false, Summary: "Failed to enable admin toolset", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
		return 1
	}

	sub := args[0]
	switch sub {
	case "replan":
		res, err := client.CallTool(ctx, "replan", map[string]any{})
		if err != nil {
			_ = printer.Print(output.Response{OK: false, Summary: "Failed to replan", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
			return 1
		}
		text := mcp.ToolText(res)
		var rr types.ReplanResult
		_ = extractJSON(text, &rr)
		lines := []string{fmt.Sprintf("archived=%d", rr.ArchivedTasks), fmt.Sprintf("carried=%d", rr.CarriedOverTasks), fmt.Sprintf("newDay=%s", rr.NewDayDate)}
		_ = printer.Print(output.Response{OK: true, Summary: "Replan completed", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}, Result: map[string]any{"replan": rr}, NextSteps: []output.NextStep{{Cmd: "taskdogctl tasks list --status today", Why: "Review new day"}}}, lines, "")
		return 0

	case "export":
		fs := flag.NewFlagSet("admin export", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		day := fs.String("day", "", "YYYY-MM-DD")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		toolArgs := map[string]any{}
		if *day != "" {
			toolArgs["day"] = *day
		}
		res, err := client.CallTool(ctx, "export_markdown", toolArgs)
		if err != nil {
			_ = printer.Print(output.Response{OK: false, Summary: "Failed to export markdown", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
			return 1
		}
		md := mcp.ToolText(res)
		lines := []string{fmt.Sprintf("bytes=%d", len(md))}
		_ = printer.Print(output.Response{OK: true, Summary: "Export generated", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}, Result: map[string]any{"markdown": md}}, lines, md)
		return 0

	case "delete-task":
		fs := flag.NewFlagSet("admin delete-task", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		id := fs.String("id", "", "Task ID")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		if strings.TrimSpace(*id) == "" {
			return 2
		}
		res, err := client.CallTool(ctx, "delete_task", map[string]any{"id": *id})
		if err != nil {
			_ = printer.Print(output.Response{OK: false, Summary: "Failed to delete task", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
			return 1
		}
		msg := mcp.ToolText(res)
		_ = printer.Print(output.Response{OK: true, Summary: "Task deleted", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}, Result: map[string]any{"message": msg}, NextSteps: []output.NextStep{{Cmd: "taskdogctl tasks list", Why: "Verify"}}}, []string{"id=" + *id}, "")
		return 0

	case "categories":
		res, err := client.CallTool(ctx, "list_categories", map[string]any{})
		if err != nil {
			_ = printer.Print(output.Response{OK: false, Summary: "Failed to list categories", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}}, []string{err.Error()}, "")
			return 1
		}
		text := mcp.ToolText(res)
		var cats []*models.Category
		_ = extractJSON(text, &cats)
		lines := []string{fmt.Sprintf("count=%d", len(cats))}
		for _, c := range cats {
			lines = append(lines, fmt.Sprintf("%s (order=%d)", c.Name, c.Order))
		}
		_ = printer.Print(output.Response{OK: true, Summary: "Categories", Context: map[string]any{"server": server, "endpoint": "/mcp", "auth_source": source}, Result: map[string]any{"categories": cats}}, lines, "")
		return 0

	default:
		return 2
	}
}
