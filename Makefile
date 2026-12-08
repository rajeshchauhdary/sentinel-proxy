.PHONY: help build run-proxy run-backend test lint clean

help:
	@echo "SentinelProxy Build & Automation System"
	@echo "Available commands:"
	@echo "  make build        - Compile Go proxy binary"
	@echo "  make run-proxy    - Run Go reverse proxy locally"
	@echo "  make run-backend  - Run mock backend server"
	@echo "  make test         - Run all unit and integration tests"
	@echo "  make lint         - Run linters on Go and Python code"
	@echo "  make clean        - Remove build artifacts and temporary files"

build:
	@cd proxy && go build -o ../bin/sentinel ./cmd/sentinel

run-proxy:
	@cd proxy && go run ./cmd/sentinel/main.go

test:
	@cd proxy && go test -v ./...

clean:
	@rm -rf bin/