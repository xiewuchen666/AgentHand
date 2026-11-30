package app

import (
	"context"
	"path/filepath"
	"testing"

	"agenthand/internal/config"
)

func TestRuntimeRegistersAll26ToolsWhenBrowserEnabled(t *testing.T) {
	cfg := config.Default()
	cfg.AgentHandHome = filepath.Join(t.TempDir(), ".agenthand")
	cfg.AgentHandDefaultDir = filepath.Join(t.TempDir(), "AgentHand")
	cfg.BrowserEnabled = true
	if err := cfg.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}

	rt, err := NewRuntime(cfg)
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer func() { _ = rt.Close() }()

	names := rt.ToolNames()
	if len(names) != 26 {
		t.Fatalf("expected 26 registered tools with browser enabled, got %d: %v", len(names), names)
	}

	// 验证不开启 browser 时隐藏 3 个浏览器工具（共 23 个）
	cfgNoBrowser := cfg
	cfgNoBrowser.BrowserEnabled = false
	rt2, err := NewRuntime(cfgNoBrowser)
	if err != nil {
		t.Fatalf("NewRuntime(no browser): %v", err)
	}
	defer func() { _ = rt2.Close() }()
	if got := len(rt2.ToolNames()); got != 23 {
		t.Fatalf("expected 23 tools without browser, got %d: %v", got, rt2.ToolNames())
	}
}

func TestRuntimeEndToEndFileTaskAndLocalRecall(t *testing.T) {
	cfg := config.Default()
	cfg.AgentHandHome = filepath.Join(t.TempDir(), ".agenthand")
	cfg.AgentHandDefaultDir = filepath.Join(t.TempDir(), "AgentHand")
	if err := cfg.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}

	rt, err := NewRuntime(cfg)
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer func() { _ = rt.Close() }()

	ctx := context.Background()

	// 1. 写入并读取文件
	if _, err := rt.Call(ctx, "file_edit", map[string]any{
		"action":  "add",
		"path":    "hello.txt",
		"content": "hello agenthand\n",
	}); err != nil {
		t.Fatalf("file_edit add failed: %v", err)
	}
	readRes, err := rt.Call(ctx, "read_file", map[string]any{"path": "hello.txt"})
	if err != nil {
		t.Fatalf("read_file failed: %v", err)
	}
	if content, _ := readRes["content"].(string); content == "" {
		t.Fatalf("unexpected read_file result: %#v", readRes)
	}

	// 2. 本地 Recall 写 + 查 + 维护
	if _, err := rt.Call(ctx, "recall_write", map[string]any{
		"target":  "card",
		"action":  "create",
		"path":    "project/agenthand",
		"title":   "AgentHand 架构",
		"tags":    []any{"mcp", "wails"},
		"content": "纯本地 MCP 运行时，支持 Cloudflare Tunnel。",
	}); err != nil {
		t.Fatalf("recall_write failed: %v", err)
	}
	searchRes, err := rt.Call(ctx, "recall_search", map[string]any{"query": "Cloudflare"})
	if err != nil {
		t.Fatalf("recall_search failed: %v", err)
	}
	if count, _ := searchRes["count"].(int); count != 1 {
		t.Fatalf("expected 1 recall hit, got %#v", searchRes)
	}

	// 3. 创建本地任务 & 检查 RuntimeOverview
	if _, err := rt.Call(ctx, "task_create", map[string]any{
		"title":                 "Phase 2 验收",
		"goal":                  "验证 26 个工具全量通过",
		"completion_conditions": []any{"go test ./... 通过"},
	}); err != nil {
		t.Fatalf("task_create failed: %v", err)
	}

	overview, err := rt.RuntimeOverview()
	if err != nil {
		t.Fatalf("RuntimeOverview failed: %v", err)
	}
	recallMap, _ := overview["recall"].(map[string]any)
	if recallMap["count"] != 1 {
		t.Fatalf("expected recall count 1 in overview, got %#v", overview)
	}
}
