# TaskDog

A task management board with HTMX UI and MCP (Model Context Protocol) server for AI integration.

## Features

- Kanban-style task board with drag-and-drop
- Task groups for organizing related work
- Daily priorities/scratchpad with markdown support
- MCP server for Claude Code integration
- Export to markdown
- Organization-based access control with API keys

## Quick Start

```bash
# Build
go build -o bin/taskdog ./cmd/server

# Run (requires MongoDB)
MONGO_URI=mongodb://localhost:27017 MONGO_DB=taskdog ./bin/taskdog
```

Server runs on `http://localhost:8080` by default.

## Authentication

TaskDog requires authentication for all operations:

- **Web UI**: Cookie-based login (stateless signed cookies)
- **MCP API**: Bearer token authentication

### Default Login Credentials

On first run, TaskDog creates a default admin user:

- **Username**: `admin`
- **Password**: `taskdog-admin-2026-01-18__Qp7uHc4vYw2nZ9kLm5sR8tX1`

### Generating an API Token for MCP

1. Log in to the web UI at `http://localhost:8080/login`
2. Navigate to **Organization** (link in the top nav bar)
3. Create a new API key with a descriptive label (e.g., "Claude Desktop")
4. **Copy the token immediately** - it is only shown once!
5. Use this token in your Claude Code settings (see below)

## Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `8080` | HTTP server port |
| `MONGO_URI` | `mongodb://localhost:27017` | MongoDB connection string |
| `MONGO_DB` | `taskdog` | MongoDB database name |
| `TASKDOG_TOOLSETS` | `tasks,board` | MCP toolsets to enable (see below) |
| `TASKDOG_AUTH_SECRET` | (insecure fallback) | **Required for production**: Secret key for signing session cookies |

> **Security Warning**: Always set `TASKDOG_AUTH_SECRET` to a strong random string in production. If not set, a fallback secret is used with a warning.

## MCP Server for Claude Code

TaskDog includes an MCP server that allows Claude Code to manage your tasks directly.

### Configure Claude Code

Add TaskDog as an MCP server in your Claude Code settings.

**Step 1: Generate an API Token**

First, log in to TaskDog and generate an API token (see "Generating an API Token for MCP" above).

**Step 2: Configure Claude Code**

Edit your Claude Code settings file:

- **Global settings**: `~/.claude/settings.json`
- **Project settings**: `.claude/settings.json` in your project root

Add the following configuration:

```json
{
  "mcpServers": {
    "taskdog": {
      "transport": "http",
      "url": "http://localhost:8080/mcp",
      "headers": {
        "Authorization": "Bearer YOUR_API_TOKEN_HERE"
      }
    }
  }
}
```

Replace `YOUR_API_TOKEN_HERE` with the token you generated from the Organization page.

**Example with a real token:**

```json
{
  "mcpServers": {
    "taskdog": {
      "transport": "http",
      "url": "http://localhost:8080/mcp",
      "headers": {
        "Authorization": "Bearer YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXoxMjM0NTY3ODkwYWJjZGVmZ2hpamtsbW5vcA"
      }
    }
  }
}
```

> **Note:** Replace `localhost:8080` with your actual TaskDog server address and port if different.

### MCP Toolsets

TaskDog organizes MCP tools into toolsets that can be enabled/disabled:

| Toolset | Default | Tools |
|---------|---------|-------|
| `tasks` | Yes | `search_tasks`, `create_task`, `update_task`, `complete_task` |
| `board` | Yes | `get_board_summary`, `get_scratchpad`, `update_scratchpad` |
| `groups` | No | `list_groups`, `create_group` |
| `admin` | No | `delete_task`, `replan`, `export_markdown`, `list_categories` |

**Enable all toolsets:**

```bash
TASKDOG_TOOLSETS=all ./bin/taskdog
```

**Enable specific toolsets:**

```bash
TASKDOG_TOOLSETS=tasks,board,groups ./bin/taskdog
```

**Enable toolsets at runtime (via MCP):**

Claude can enable additional toolsets using the `enable_toolset` tool:

```
Use enable_toolset with toolset "groups" to manage task groups
Use enable_toolset with toolset "admin" for replan and delete operations
Use enable_toolset with toolset "all" to enable everything
```

### Available MCP Tools

#### Tasks (`tasks` toolset)

- **search_tasks** - Search tasks by status, category, parentId, groupId
- **create_task** - Create a new task (title required; optional: description, status, priority, category, groupId, parentId)
- **update_task** - Update task fields by ID
- **complete_task** - Mark a task as done

#### Board (`board` toolset)

- **get_board_summary** - Get task counts by status and group progress
- **get_scratchpad** - Get today's scratchpad/priorities (or specify day)
- **update_scratchpad** - Update scratchpad content (markdown)

#### Groups (`groups` toolset)

- **list_groups** - List all groups with completion progress
- **create_group** - Create a new group (title required)

#### Admin (`admin` toolset)

- **delete_task** - Permanently delete a task
- **replan** - Archive completed tasks and start a new day
- **export_markdown** - Export board state as markdown
- **list_categories** - List all task categories

### MCP Resources

TaskDog also exposes MCP resources for reading board state:

- `taskdog://board/today` - Current board with all active tasks (JSON)
- `taskdog://scratchpad/today` - Today's priorities/notes (Markdown)
- `taskdog://board/summary` - Task counts and group progress (JSON)

## Deploy as systemd Service

TaskDog includes smdctl configuration for running as a persistent service:

```bash
# Install and start
make install

# Or manually with smdctl
smdctl deploy

# Check status
smdctl status taskdog

# View logs
smdctl logs -f taskdog
```

## API Endpoints

All API endpoints require authentication via session cookie (web UI) or are accessed through MCP with Bearer token.

### Tasks
- `GET /api/tasks` - List active tasks
- `POST /api/tasks` - Create task
- `PUT /api/tasks/{id}` - Update task
- `DELETE /api/tasks/{id}` - Delete task
- `PATCH /api/tasks/{id}/status` - Update status (for drag-drop)
- `POST /api/tasks/{id}/complete` - Mark done
- `POST /api/tasks/{id}/archive` - Archive task

### Groups
- `GET /api/groups` - List groups
- `POST /api/groups` - Create group
- `PUT /api/groups/{id}` - Update group
- `DELETE /api/groups/{id}` - Delete group (cascades: deletes all tasks in group)

### Board
- `GET /api/board/summary` - Board statistics
- `POST /api/board/replan` - Archive done tasks, start new day
- `GET /api/board/export` - Export as markdown
- `GET /api/board/scratchpad` - Get scratchpad
- `PUT /api/board/scratchpad` - Update scratchpad

### Auth
- `GET /login` - Login page
- `POST /login` - Authenticate
- `POST /logout` - Logout
- `GET /org` - Organization settings (API keys)
- `POST /api/org/keys` - Create API key
- `POST /api/org/keys/{id}/revoke` - Revoke API key

### MCP
- `POST /mcp` - MCP JSON-RPC endpoint (requires Bearer token)

## Development

```bash
# Install templ CLI
go install github.com/a-h/templ/cmd/templ@latest

# Generate templ files
templ generate

# Build
go build -o bin/taskdog ./cmd/server

# Run with hot reload (requires air)
air
```

## License

MIT
