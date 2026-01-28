.PHONY: dev build build-cli clean run test generate install install-cli redeploy

# Development with hot reload
dev:
	@echo "Starting development server with hot reload..."
	@air

# Generate templ files
generate:
	@templ generate

# Build production binary
build: generate
	@echo "Building production binary..."
	@CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/taskdog ./cmd/server
	@echo "Binary created: bin/taskdog"
	@ls -lh bin/taskdog

# Build CLI binary
build-cli:
	@echo "Building CLI binary..."
	@go build -o bin/taskdogctl ./cmd/taskdogctl
	@echo "Binary created: bin/taskdogctl"
	@ls -lh bin/taskdogctl

# Install CLI binary to ~/.local/bin
install-cli: build-cli
	@echo "Installing CLI binary to $$HOME/.local/bin/taskdogctl..."
	@mkdir -p $$HOME/.local/bin
	@cp bin/taskdogctl $$HOME/.local/bin/taskdogctl
	@echo "Installed: $$HOME/.local/bin/taskdogctl"

# Run the server
run:
	@go run ./cmd/server

# Run tests
test:
	@go test -race -v ./...

# Clean build artifacts
clean:
	@rm -rf bin/ tmp/
	@find . -name '*_templ.go' -delete
	@echo "Cleaned build artifacts."

# Install development tools
deps:
	@echo "Installing Go tools..."
	@go install github.com/a-h/templ/cmd/templ@latest
	@go install github.com/air-verse/air@latest
	@echo "Installing Go module dependencies..."
	@go mod tidy
	@echo "Done!"

# Format code
fmt:
	@go fmt ./...
	@templ fmt ./views

# Install: build and deploy as smdctl service
install: build
	@smdctl stop taskdog 2>/dev/null || true
	@smdctl rm -f taskdog 2>/dev/null || true
	@smdctl run -f smdctl.yml
	@smdctl status taskdog

# Redeploy: rebuild and restart service
redeploy: build
	@smdctl stop taskdog
	@smdctl rm -f taskdog
	@smdctl run -f smdctl.yml
	@smdctl status taskdog
