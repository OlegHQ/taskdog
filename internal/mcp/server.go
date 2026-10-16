package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/nexo-tech/taskdog/internal/repo"
	"github.com/nexo-tech/taskdog/internal/service"
)

// Toolset names
const (
	ToolsetTasks  = "tasks"  // search_tasks, create_task, update_task, complete_task
	ToolsetBoard  = "board"  // get_board_summary, get_scratchpad, update_scratchpad
	ToolsetGroups = "groups" // list_groups, create_group
	ToolsetAdmin  = "admin"  // replan, export_markdown, delete_task, list_categories
)

// DefaultToolsets are enabled by default
var DefaultToolsets = []string{ToolsetTasks, ToolsetBoard}

// Server is the MCP server for TaskDog
type Server struct {
	tasks           *repo.TaskRepo
	groups          *repo.GroupRepo
	scratchpads     *repo.ScratchpadRepo
	snapshots       *repo.SnapshotRepo
	categories      *repo.CategoryRepo
	board           *service.BoardService
	enabledToolsets map[string]bool
}

// NewServer creates a new MCP server with initial toolsets
func NewServer(
	tasks *repo.TaskRepo,
	groups *repo.GroupRepo,
	scratchpads *repo.ScratchpadRepo,
	snapshots *repo.SnapshotRepo,
	categories *repo.CategoryRepo,
	board *service.BoardService,
	initialToolsets []string,
) *Server {
	enabled := make(map[string]bool)
	for _, ts := range initialToolsets {
		enabled[ts] = true
	}
	return &Server{
		tasks:           tasks,
		groups:          groups,
		scratchpads:     scratchpads,
		snapshots:       snapshots,
		categories:      categories,
		board:           board,
		enabledToolsets: enabled,
	}
}

// JSON-RPC types
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type Response struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id"`
	Result  any    `json:"result,omitempty"`
	Error   *Error `json:"error,omitempty"`
}

type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// MCP Protocol types
type InitializeParams struct {
	ProtocolVersion string `json:"protocolVersion"`
	ClientInfo      struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"clientInfo"`
}

type InitializeResult struct {
	ProtocolVersion string     `json:"protocolVersion"`
	ServerInfo      ServerInfo `json:"serverInfo"`
	Capabilities    struct {
		Tools     *ToolsCapability     `json:"tools,omitempty"`
		Resources *ResourcesCapability `json:"resources,omitempty"`
	} `json:"capabilities"`
}

type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type ToolsCapability struct {
	ListChanged bool `json:"listChanged,omitempty"`
}

type ResourcesCapability struct{}

type ToolsListResult struct {
	Tools []Tool `json:"tools"`
}

type Tool struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	InputSchema JSONSchema `json:"inputSchema"`
}

type JSONSchema struct {
	Type       string                    `json:"type"`
	Properties map[string]PropertySchema `json:"properties,omitempty"`
	Required   []string                  `json:"required,omitempty"`
}

type PropertySchema struct {
	Type        string   `json:"type"`
	Description string   `json:"description,omitempty"`
	Enum        []string `json:"enum,omitempty"`
}

type CallToolParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type CallToolResult struct {
	Content []ContentItem `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

type ContentItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Resource types
type Resource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
}

type ResourcesListResult struct {
	Resources []Resource `json:"resources"`
}

type ReadResourceParams struct {
	URI string `json:"uri"`
}

type ReadResourceResult struct {
	Contents []ResourceContent `json:"contents"`
}

type ResourceContent struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Text     string `json:"text,omitempty"`
}

// HandleMCP handles HTTP MCP requests
func (s *Server) HandleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, nil, -32700, "Parse error: "+err.Error())
		return
	}

	resp := s.handleRequest(r.Context(), req)
	writeJSON(w, resp)
}

func writeJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func writeJSONError(w http.ResponseWriter, id any, code int, message string) {
	writeJSON(w, Response{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &Error{Code: code, Message: message},
	})
}

func errorResponse(id any, code int, message string) *Response {
	return &Response{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &Error{Code: code, Message: message},
	}
}

func (s *Server) handleRequest(ctx context.Context, req Request) *Response {
	switch req.Method {
	case "initialize":
		return s.handleInitialize(req)
	case "initialized":
		return &Response{JSONRPC: "2.0", ID: req.ID, Result: struct{}{}}
	case "tools/list":
		return s.handleToolsList(req)
	case "tools/call":
		return s.handleToolsCall(ctx, req)
	case "resources/list":
		return s.handleResourcesList(req)
	case "resources/read":
		return s.handleResourcesRead(ctx, req)
	default:
		return &Response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error: &Error{
				Code:    -32601,
				Message: "Method not found: " + req.Method,
			},
		}
	}
}

func (s *Server) handleInitialize(req Request) *Response {
	result := InitializeResult{
		ProtocolVersion: "2024-11-05",
		ServerInfo: ServerInfo{
			Name:    "taskdog",
			Version: "1.0.0",
		},
	}
	result.Capabilities.Tools = &ToolsCapability{ListChanged: true}
	result.Capabilities.Resources = &ResourcesCapability{}

	return &Response{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  result,
	}
}

func (s *Server) handleToolsList(req Request) *Response {
	var tools []Tool

	// Always include enable_toolset meta-tool
	tools = append(tools, Tool{
		Name:        "enable_toolset",
		Description: "Enable tool groups: groups, admin",
		InputSchema: JSONSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"toolset": {Type: "string", Description: "Toolset to enable", Enum: []string{"groups", "admin", "all"}},
			},
			Required: []string{"toolset"},
		},
	})

	// Tasks toolset (default)
	if s.enabledToolsets[ToolsetTasks] {
		tools = append(tools,
			Tool{
				Name:        "search_tasks",
				Description: "Search tasks by status, category, parentId, groupId",
				InputSchema: JSONSchema{
					Type: "object",
					Properties: map[string]PropertySchema{
						"status":   {Type: "string", Enum: []string{"backlog", "today", "in_progress", "deferred", "done"}},
						"category": {Type: "string"},
						"parentId": {Type: "string", Description: "Get subtasks of parent"},
						"groupId":  {Type: "string", Description: "Filter by group"},
					},
				},
			},
			Tool{
				Name:        "create_task",
				Description: "Create a new task",
				InputSchema: JSONSchema{
					Type: "object",
					Properties: map[string]PropertySchema{
						"title":       {Type: "string"},
						"description": {Type: "string"},
						"status":      {Type: "string", Enum: []string{"backlog", "today", "in_progress", "deferred", "done"}},
						"priority":    {Type: "string", Enum: []string{"P0", "P1", "P2", "P3", "P4"}},
						"category":    {Type: "string"},
						"groupId":     {Type: "string"},
						"parentId":    {Type: "string"},
					},
					Required: []string{"title"},
				},
			},
			Tool{
				Name:        "update_task",
				Description: "Update task fields",
				InputSchema: JSONSchema{
					Type: "object",
					Properties: map[string]PropertySchema{
						"id":          {Type: "string"},
						"title":       {Type: "string"},
						"description": {Type: "string"},
						"status":      {Type: "string", Enum: []string{"backlog", "today", "in_progress", "deferred", "done"}},
						"priority":    {Type: "string", Enum: []string{"P0", "P1", "P2", "P3", "P4"}},
						"category":    {Type: "string"},
						"groupId":     {Type: "string"},
					},
					Required: []string{"id"},
				},
			},
			Tool{
				Name:        "complete_task",
				Description: "Mark task as done",
				InputSchema: JSONSchema{
					Type: "object",
					Properties: map[string]PropertySchema{
						"id": {Type: "string"},
					},
					Required: []string{"id"},
				},
			},
		)
	}

	// Board toolset (default)
	if s.enabledToolsets[ToolsetBoard] {
		tools = append(tools,
			Tool{
				Name:        "get_board_summary",
				Description: "Task counts by status, group progress",
				InputSchema: JSONSchema{Type: "object"},
			},
			Tool{
				Name:        "get_scratchpad",
				Description: "Get day's scratchpad (defaults today)",
				InputSchema: JSONSchema{
					Type: "object",
					Properties: map[string]PropertySchema{
						"day": {Type: "string", Description: "YYYY-MM-DD"},
					},
				},
			},
			Tool{
				Name:        "update_scratchpad",
				Description: "Update scratchpad content",
				InputSchema: JSONSchema{
					Type: "object",
					Properties: map[string]PropertySchema{
						"content": {Type: "string"},
						"day":     {Type: "string", Description: "YYYY-MM-DD"},
					},
					Required: []string{"content"},
				},
			},
		)
	}

	// Groups toolset (optional)
	if s.enabledToolsets[ToolsetGroups] {
		tools = append(tools,
			Tool{
				Name:        "list_groups",
				Description: "List groups with progress",
				InputSchema: JSONSchema{Type: "object"},
			},
			Tool{
				Name:        "create_group",
				Description: "Create a group",
				InputSchema: JSONSchema{
					Type: "object",
					Properties: map[string]PropertySchema{
						"title":       {Type: "string"},
						"description": {Type: "string"},
						"priority":    {Type: "string", Enum: []string{"P0", "P1", "P2", "P3", "P4"}},
						"category":    {Type: "string"},
						"color":       {Type: "string"},
					},
					Required: []string{"title"},
				},
			},
		)
	}

	// Admin toolset (optional)
	if s.enabledToolsets[ToolsetAdmin] {
		tools = append(tools,
			Tool{
				Name:        "delete_task",
				Description: "Delete task permanently",
				InputSchema: JSONSchema{
					Type: "object",
					Properties: map[string]PropertySchema{
						"id": {Type: "string"},
					},
					Required: []string{"id"},
				},
			},
			Tool{
				Name:        "replan",
				Description: "Archive done tasks, start new day",
				InputSchema: JSONSchema{Type: "object"},
			},
			Tool{
				Name:        "export_markdown",
				Description: "Export board as markdown",
				InputSchema: JSONSchema{
					Type: "object",
					Properties: map[string]PropertySchema{
						"day": {Type: "string", Description: "YYYY-MM-DD"},
					},
				},
			},
			Tool{
				Name:        "list_categories",
				Description: "List all categories",
				InputSchema: JSONSchema{Type: "object"},
			},
		)
	}

	return &Response{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  ToolsListResult{Tools: tools},
	}
}

func (s *Server) handleToolsCall(ctx context.Context, req Request) *Response {
	var params CallToolParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return &Response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error: &Error{
				Code:    -32602,
				Message: "Invalid params: " + err.Error(),
			},
		}
	}

	result, err := s.callTool(ctx, params.Name, params.Arguments)
	if err != nil {
		return &Response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: CallToolResult{
				Content: []ContentItem{{Type: "text", Text: "Error: " + err.Error()}},
				IsError: true,
			},
		}
	}

	return &Response{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  result,
	}
}

func (s *Server) handleResourcesList(req Request) *Response {
	resources := []Resource{
		{
			URI:         "taskdog://board/today",
			Name:        "Today's Board",
			Description: "Current board state with all active tasks",
			MimeType:    "application/json",
		},
		{
			URI:         "taskdog://scratchpad/today",
			Name:        "Today's Scratchpad",
			Description: "Daily priorities and notes",
			MimeType:    "text/markdown",
		},
		{
			URI:         "taskdog://board/summary",
			Name:        "Board Summary",
			Description: "Task counts by status, group progress",
			MimeType:    "application/json",
		},
	}

	return &Response{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  ResourcesListResult{Resources: resources},
	}
}

func (s *Server) handleResourcesRead(ctx context.Context, req Request) *Response {
	var params ReadResourceParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, -32602, "Invalid params")
	}

	var content ResourceContent
	content.URI = params.URI

	switch params.URI {
	case "taskdog://board/today":
		tasks, err := s.tasks.ListActive(ctx)
		if err != nil {
			return errorResponse(req.ID, -32603, err.Error())
		}
		data, _ := json.MarshalIndent(tasks, "", "  ")
		content.MimeType = "application/json"
		content.Text = string(data)

	case "taskdog://scratchpad/today":
		day := time.Now().Format("2006-01-02")
		scratchpad, err := s.scratchpads.GetOrCreate(ctx, day)
		if err != nil {
			return errorResponse(req.ID, -32603, err.Error())
		}
		content.MimeType = "text/markdown"
		content.Text = scratchpad.Content

	case "taskdog://board/summary":
		summary, err := s.board.GetBoardSummary(ctx)
		if err != nil {
			return errorResponse(req.ID, -32603, err.Error())
		}
		data, _ := json.MarshalIndent(summary, "", "  ")
		content.MimeType = "application/json"
		content.Text = string(data)

	default:
		return errorResponse(req.ID, -32602, "Unknown resource: "+params.URI)
	}

	return &Response{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  ReadResourceResult{Contents: []ResourceContent{content}},
	}
}
