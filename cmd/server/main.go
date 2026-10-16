package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/nexo-tech/taskdog/internal/auth"
	"github.com/nexo-tech/taskdog/internal/db"
	"github.com/nexo-tech/taskdog/internal/handlers"
	"github.com/nexo-tech/taskdog/internal/mcp"
	"github.com/nexo-tech/taskdog/internal/repo"
	"github.com/nexo-tech/taskdog/internal/service"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

//go:embed static
var staticFS embed.FS

func main() {
	// Configuration
	mongoURI := getEnv("MONGO_URI", "mongodb://oracle-vm:27017")
	mongoDBName := getEnv("MONGO_DB", "taskdog")
	port := getEnv("PORT", "8080")
	toolsetsEnv := getEnv("TASKDOG_TOOLSETS", "tasks,board")

	// Parse toolsets from env
	var initialToolsets []string
	if toolsetsEnv == "all" {
		initialToolsets = []string{"tasks", "board", "groups", "admin"}
	} else {
		initialToolsets = strings.Split(toolsetsEnv, ",")
	}

	// Connect to MongoDB
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	database, err := db.Connect(ctx, mongoURI, mongoDBName)
	if err != nil {
		log.Fatalf("Failed to connect to MongoDB: %v", err)
	}
	log.Printf("Connected to MongoDB: %s/%s", mongoURI, mongoDBName)

	// Initialize collections
	collections := db.NewCollections(database)

	// Initialize repositories
	taskRepo := repo.NewTaskRepo(collections.Tasks)
	groupRepo := repo.NewGroupRepo(collections.Groups)
	scratchpadRepo := repo.NewScratchpadRepo(collections.Scratchpads)
	snapshotRepo := repo.NewSnapshotRepo(collections.Snapshots)
	categoryRepo := repo.NewCategoryRepo(collections.Categories)
	orgRepo := repo.NewOrgRepo(collections.Orgs)
	userRepo := repo.NewUserRepo(collections.Users)
	apiKeyRepo := repo.NewAPIKeyRepo(collections.APIKeys)

	// Create indexes
	ctx = context.Background()
	if err := taskRepo.EnsureIndexes(ctx); err != nil {
		log.Printf("Warning: failed to create task indexes: %v", err)
	}
	if err := groupRepo.EnsureIndexes(ctx); err != nil {
		log.Printf("Warning: failed to create group indexes: %v", err)
	}
	if err := scratchpadRepo.EnsureIndexes(ctx); err != nil {
		log.Printf("Warning: failed to create scratchpad indexes: %v", err)
	}
	if err := snapshotRepo.EnsureIndexes(ctx); err != nil {
		log.Printf("Warning: failed to create snapshot indexes: %v", err)
	}
	if err := categoryRepo.EnsureIndexes(ctx); err != nil {
		log.Printf("Warning: failed to create category indexes: %v", err)
	}
	if err := orgRepo.EnsureIndexes(ctx); err != nil {
		log.Printf("Warning: failed to create org indexes: %v", err)
	}
	if err := userRepo.EnsureIndexes(ctx); err != nil {
		log.Printf("Warning: failed to create user indexes: %v", err)
	}
	if err := apiKeyRepo.EnsureIndexes(ctx); err != nil {
		log.Printf("Warning: failed to create api_key indexes: %v", err)
	}

	// Bootstrap: ensure default org and admin user exist
	defaultOrg, err := orgRepo.GetOrCreateDefault(ctx)
	if err != nil {
		log.Fatalf("Failed to create default org: %v", err)
	}
	log.Printf("Default org: %s (%s)", defaultOrg.Name, defaultOrg.ID.Hex())

	_, err = userRepo.CreateDefaultAdmin(ctx, defaultOrg.ID)
	if err != nil {
		log.Fatalf("Failed to create default admin: %v", err)
	}

	// Migration: backfill org_id on existing documents
	runOrgMigration(ctx, defaultOrg.ID, taskRepo, groupRepo, categoryRepo, scratchpadRepo, snapshotRepo)

	// Initialize services
	boardService := service.NewBoardService(taskRepo, groupRepo, scratchpadRepo, snapshotRepo, categoryRepo)

	// Initialize handlers
	taskHandlers := handlers.NewTaskHandlers(taskRepo, boardService)
	groupHandlers := handlers.NewGroupHandlers(groupRepo, taskRepo, boardService)
	boardHandlers := handlers.NewBoardHandlers(boardService, scratchpadRepo, snapshotRepo, categoryRepo)
	pageHandlers := handlers.NewPageHandlers(taskRepo, groupRepo, scratchpadRepo, snapshotRepo, categoryRepo, boardService)
	authHandlers := handlers.NewAuthHandlers(userRepo, apiKeyRepo, orgRepo, defaultOrg.ID)
	mcpServer := mcp.NewServer(taskRepo, groupRepo, scratchpadRepo, snapshotRepo, categoryRepo, boardService, initialToolsets)

	// Initialize auth middleware (stateless cookie auth + API key auth)
	authMiddleware := auth.NewMiddleware(apiKeyRepo)

	// Setup router
	mux := http.NewServeMux()

	// Static files (public)
	staticSub, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticSub))))

	// Auth pages (public)
	mux.HandleFunc("GET /login", authHandlers.HandleLoginPage)
	mux.HandleFunc("POST /login", authHandlers.HandleLogin)
	mux.HandleFunc("POST /logout", authHandlers.HandleLogout)

	// Helper for requiring login
	requireLogin := authMiddleware.RequireLogin

	// Board pages (require login)
	mux.Handle("GET /", requireLogin(http.HandlerFunc(pageHandlers.HandleBoardPage)))
	mux.Handle("GET /archive", requireLogin(http.HandlerFunc(pageHandlers.HandleArchivePage)))
	mux.Handle("GET /tasks/{id}/subtasks", requireLogin(http.HandlerFunc(pageHandlers.HandleSubtasksPage)))

	// Org admin pages (require login)
	mux.Handle("GET /org", requireLogin(http.HandlerFunc(authHandlers.HandleOrgPage)))

	// Fragments (HTMX partials) - require login
	mux.Handle("GET /fragments/tasks/{id}/edit", requireLogin(http.HandlerFunc(pageHandlers.HandleTaskEditFragment)))
	mux.Handle("GET /fragments/board/priorities-edit", requireLogin(http.HandlerFunc(pageHandlers.HandlePrioritiesEditFragment)))
	mux.Handle("GET /fragments/board/export-preview", requireLogin(http.HandlerFunc(pageHandlers.HandleExportPreviewFragment)))
	mux.Handle("GET /fragments/groups/new", requireLogin(http.HandlerFunc(pageHandlers.HandleGroupCreateFragment)))

	// API - Tasks (require login via cookie)
	mux.Handle("GET /api/tasks", requireLogin(http.HandlerFunc(taskHandlers.HandleListTasks)))
	mux.Handle("GET /api/tasks/archived", requireLogin(http.HandlerFunc(taskHandlers.HandleListArchivedTasks)))
	mux.Handle("GET /api/tasks/{id}", requireLogin(http.HandlerFunc(taskHandlers.HandleGetTask)))
	mux.Handle("POST /api/tasks", requireLogin(http.HandlerFunc(taskHandlers.HandleCreateTask)))
	mux.Handle("PUT /api/tasks/{id}", requireLogin(http.HandlerFunc(taskHandlers.HandleUpdateTask)))
	mux.Handle("PATCH /api/tasks/{id}/status", requireLogin(http.HandlerFunc(taskHandlers.HandleUpdateTaskStatus)))
	mux.Handle("POST /api/tasks/{id}/complete", requireLogin(http.HandlerFunc(taskHandlers.HandleCompleteTask)))
	mux.Handle("POST /api/tasks/{id}/archive", requireLogin(http.HandlerFunc(taskHandlers.HandleArchiveTask)))
	mux.Handle("DELETE /api/tasks/{id}", requireLogin(http.HandlerFunc(taskHandlers.HandleDeleteTask)))

	// API - Groups (require login via cookie)
	mux.Handle("GET /api/groups", requireLogin(http.HandlerFunc(groupHandlers.HandleListGroups)))
	mux.Handle("GET /api/groups/{id}", requireLogin(http.HandlerFunc(groupHandlers.HandleGetGroup)))
	mux.Handle("GET /api/groups/{id}/progress", requireLogin(http.HandlerFunc(groupHandlers.HandleGetGroupProgress)))
	mux.Handle("POST /api/groups", requireLogin(http.HandlerFunc(groupHandlers.HandleCreateGroup)))
	mux.Handle("PUT /api/groups/{id}", requireLogin(http.HandlerFunc(groupHandlers.HandleUpdateGroup)))
	mux.Handle("POST /api/groups/{id}/archive", requireLogin(http.HandlerFunc(groupHandlers.HandleArchiveGroup)))
	mux.Handle("DELETE /api/groups/{id}", requireLogin(http.HandlerFunc(groupHandlers.HandleDeleteGroup)))

	// API - Board (require login via cookie)
	mux.Handle("GET /api/board/summary", requireLogin(http.HandlerFunc(boardHandlers.HandleGetBoardSummary)))
	mux.Handle("POST /api/board/replan", requireLogin(http.HandlerFunc(boardHandlers.HandleReplan)))
	mux.Handle("GET /api/board/export", requireLogin(http.HandlerFunc(boardHandlers.HandleExportMarkdown)))
	mux.Handle("GET /api/board/scratchpad", requireLogin(http.HandlerFunc(boardHandlers.HandleGetScratchpad)))
	mux.Handle("PUT /api/board/scratchpad", requireLogin(http.HandlerFunc(boardHandlers.HandleUpdateScratchpad)))
	mux.Handle("GET /api/board/snapshots", requireLogin(http.HandlerFunc(boardHandlers.HandleListSnapshots)))
	mux.Handle("GET /api/board/snapshots/{day}", requireLogin(http.HandlerFunc(boardHandlers.HandleGetSnapshot)))

	// API - Categories (require login via cookie)
	mux.Handle("GET /api/categories", requireLogin(http.HandlerFunc(boardHandlers.HandleListCategories)))

	// API - Org keys (require login via cookie)
	mux.Handle("POST /api/org/keys", requireLogin(http.HandlerFunc(authHandlers.HandleCreateAPIKey)))
	mux.Handle("POST /api/org/keys/{id}/revoke", requireLogin(http.HandlerFunc(authHandlers.HandleRevokeAPIKey)))

	// MCP Server (HTTP transport) - requires Bearer token (NOT cookie)
	mux.Handle("POST /mcp", authMiddleware.RequireAPIKey(http.HandlerFunc(mcpServer.HandleMCP)))

	// Start server
	addr := ":" + port
	log.Printf("TaskDog server starting on http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// runOrgMigration ensures all existing documents have an org_id
func runOrgMigration(
	ctx context.Context,
	orgID primitive.ObjectID,
	tasks *repo.TaskRepo,
	groups *repo.GroupRepo,
	categories *repo.CategoryRepo,
	scratchpads *repo.ScratchpadRepo,
	snapshots *repo.SnapshotRepo,
) {
	log.Printf("Running org_id migration...")

	if n, err := tasks.BackfillOrgID(ctx, orgID); err != nil {
		log.Printf("Warning: failed to backfill task org_id: %v", err)
	} else if n > 0 {
		log.Printf("Migrated %d tasks with org_id", n)
	}

	if n, err := groups.BackfillOrgID(ctx, orgID); err != nil {
		log.Printf("Warning: failed to backfill group org_id: %v", err)
	} else if n > 0 {
		log.Printf("Migrated %d groups with org_id", n)
	}

	if n, err := categories.BackfillOrgID(ctx, orgID); err != nil {
		log.Printf("Warning: failed to backfill category org_id: %v", err)
	} else if n > 0 {
		log.Printf("Migrated %d categories with org_id", n)
	}

	if n, err := scratchpads.BackfillOrgID(ctx, orgID); err != nil {
		log.Printf("Warning: failed to backfill scratchpad org_id: %v", err)
	} else if n > 0 {
		log.Printf("Migrated %d scratchpads with org_id", n)
	}

	if n, err := snapshots.BackfillOrgID(ctx, orgID); err != nil {
		log.Printf("Warning: failed to backfill snapshot org_id: %v", err)
	} else if n > 0 {
		log.Printf("Migrated %d snapshots with org_id", n)
	}
}
