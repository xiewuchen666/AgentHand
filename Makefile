.PHONY: help frontend vet test build-cli build-wsl-helper build-desktop clean

VERSION ?= 0.0.0-dev
COMMIT ?= $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || echo unknown)
GITHUB_REPO ?= xiewuchen666/AgentHand
LDFLAGS := -s -w -X agenthand/internal/buildinfo.Version=$(VERSION) -X agenthand/internal/buildinfo.Commit=$(COMMIT) -X agenthand/internal/buildinfo.BuildDate=$(BUILD_DATE) -X agenthand/internal/buildinfo.GitHubRepo=$(GITHUB_REPO)

help:
	@echo "AgentHand 常用构建命令:"
	@echo "  make frontend         构建 React + TypeScript 前端"
	@echo "  make vet              执行 go vet ./..."
	@echo "  make test             执行全仓 Go 单元测试"
	@echo "  make build-cli        构建无头命令行工具 agenthand"
	@echo "  make build-wsl-helper 交叉编译 Linux amd64 WSL 文件助手"
	@echo "  make build-desktop    构建当前平台桌面端应用"
	@echo "  make clean            清理构建产物"

frontend:
	cd frontend && npm install && npm run build

vet:
	go vet ./...

test:
	go test ./... -count=1

build-cli:
	go build -ldflags "$(LDFLAGS)" -o bin/agenthand ./cmd/agenthand

build-wsl-helper:
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/agenthand-wsl-helper ./cmd/agenthand-wsl-helper

build-desktop: frontend
	wails build -skipbindings -s -ldflags "$(LDFLAGS)"

clean:
	rm -rf bin dist build/bin frontend/dist
