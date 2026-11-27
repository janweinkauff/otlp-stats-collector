BINARY := otlp-stats-collector
IMAGE  := otlp-stats-collector:latest

.PHONY: all build test lint vet run docker clean fmt help

all: lint test build ## Run lint, tests and build

build: ## Build the binary
	go build -o $(BINARY) .

test: ## Run unit tests with race detector
	go test -v -race ./...

lint: ## Run golangci-lint
	golangci-lint run ./...

vet: ## Run go vet
	go vet ./...

fmt: ## Format code with gofmt
	gofmt -s -w .

run: build ## Build and run the service locally
	./$(BINARY)

docker: ## Build the docker image
	docker build -t $(IMAGE) .

clean: ## Remove build artifacts
	rm -f $(BINARY)

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-10s %s\n", $$1, $$2}'
