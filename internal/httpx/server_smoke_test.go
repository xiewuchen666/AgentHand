package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agenthand/internal/app"
	"agenthand/internal/config"
	"agenthand/internal/mcp"
)

func TestServeSmokeHealthContextAndMCP(t *testing.T) {
	// 挑选一个空闲回环端口
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	cfg := config.Default()
	cfg.AgentHandHome = filepath.Join(t.TempDir(), ".agenthand")
	cfg.AgentHandDefaultDir = filepath.Join(t.TempDir(), "AgentHand")
	cfg.Port = port
	cfg.AuthToken = "test-bearer-token"
	if err := cfg.Normalize(); err != nil {
		t.Fatalf("normalize config: %v", err)
	}

	rt, err := app.NewRuntime(cfg)
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer func() { _ = rt.Close() }()

	server := mcp.NewServer(rt, cfg)
	ctx, cancel := context.WithCancel(context.Background())
	serveErr := make(chan error, 1)
	go func() { serveErr <- Serve(ctx, server, rt, cfg) }()
	defer func() {
		cancel()
		if err := <-serveErr; err != nil {
			t.Errorf("Serve returned error: %v", err)
		}
	}()

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	client := &http.Client{Timeout: 5 * time.Second}

	// 等待服务监听就绪
	var ready bool
	for i := 0; i < 40; i++ {
		resp, err := client.Get(baseURL + "/healthz")
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK && strings.Contains(string(body), `"agenthand"`) {
				ready = true
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ready {
		t.Fatal("server did not become ready on /healthz")
	}

	// 1. 验证未带 Token 访问 /mcp 被 401 拦截
	unauthResp, err := client.Post(baseURL+"/mcp", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatalf("unauthenticated /mcp request failed: %v", err)
	}
	_ = unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated /mcp, got %d", unauthResp.StatusCode)
	}

	// 2. 验证带 Token 调用 MCP tools/list
	mcpReqBody := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/mcp", bytes.NewReader(mcpReqBody))
	req.Header.Set("Authorization", "Bearer test-bearer-token")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("tools/list request failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("tools/list status = %d, body = %s", resp.StatusCode, string(body))
	}
	if !strings.Contains(string(body), `"agenthand_context"`) || !strings.Contains(string(body), `"workspace_context"`) {
		t.Fatalf("tools/list missing expected tools: %s", string(body))
	}

	// 3. 验证调用 agenthand_context
	callBody := []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"agenthand_context","arguments":{}}}`)
	callReq, _ := http.NewRequest(http.MethodPost, baseURL+"/mcp", bytes.NewReader(callBody))
	callReq.Header.Set("Authorization", "Bearer test-bearer-token")
	callReq.Header.Set("Content-Type", "application/json")
	callReq.Header.Set("Accept", "application/json, text/event-stream")
	callResp, err := client.Do(callReq)
	if err != nil {
		t.Fatalf("tools/call request failed: %v", err)
	}
	callOut, _ := io.ReadAll(callResp.Body)
	_ = callResp.Body.Close()
	if callResp.StatusCode != http.StatusOK {
		t.Fatalf("tools/call status = %d, body = %s", callResp.StatusCode, string(callOut))
	}
	var rpc map[string]any
	if err := json.Unmarshal(callOut, &rpc); err != nil {
		t.Fatalf("decode tools/call response: %v (raw=%s)", err, string(callOut))
	}
	if !strings.Contains(string(callOut), `"recall_local"`) {
		t.Fatalf("unexpected agenthand_context result: %s", string(callOut))
	}

	// 4. 验证 /internal/runtime/status
	statusReq, _ := http.NewRequest(http.MethodGet, baseURL+"/internal/runtime/status", nil)
	statusReq.Header.Set("Authorization", "Bearer test-bearer-token")
	statusResp, err := client.Do(statusReq)
	if err != nil {
		t.Fatalf("runtime status request failed: %v", err)
	}
	statusBody, _ := io.ReadAll(statusResp.Body)
	_ = statusResp.Body.Close()
	if statusResp.StatusCode != http.StatusOK || !strings.Contains(string(statusBody), `"ok":true`) {
		t.Fatalf("unexpected runtime status: %d %s", statusResp.StatusCode, string(statusBody))
	}
}
