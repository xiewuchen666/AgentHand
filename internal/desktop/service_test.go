package desktop

import (
	"context"
	"net"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopManagerLifecycleAndConfigApply(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	home := filepath.Join(t.TempDir(), ".agenthand")
	defaultDir := filepath.Join(t.TempDir(), "AgentHand")
	t.Setenv("AGENTHAND_HOME", home)
	t.Setenv("AGENTHAND_DEFAULT_DIR", defaultDir)

	mgr, err := NewManager()
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Stop() }()

	// 全新安装未选过连接方式时，不应在启动时自动运行。
	if mgr.ShouldAutoStartRuntime() {
		t.Fatal("expected ShouldAutoStartRuntime=false before user chooses a connection mode")
	}

	cfg := mgr.Snapshot().Config
	cfg.Port = port
	cfg.AuthToken = "ah_test_token"
	snap, err := mgr.SaveAndApplyConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("SaveAndApplyConfig: %v", err)
	}
	if snap.Config.Port != port || snap.AuthMode != "token" {
		t.Fatalf("unexpected snapshot after save: %+v", snap)
	}

	if err := mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	snapRunning := mgr.Snapshot()
	if !snapRunning.Running || !strings.HasSuffix(snapRunning.LocalMCPURL, "/mcp") {
		t.Fatalf("expected running snapshot, got: %+v", snapRunning)
	}
	if snapRunning.ConnectionMode != "local" || !mgr.ShouldAutoStartRuntime() {
		t.Fatalf("expected connection_mode=local remembered after Start, got %q", snapRunning.ConnectionMode)
	}
	if snapRunning.Overview == nil {
		t.Fatal("expected non-nil overview when running")
	}

	tok, err := GenerateAuthToken()
	if err != nil || !strings.HasPrefix(tok, "ah_") || len(tok) < 32 {
		t.Fatalf("unexpected generated token: %q err=%v", tok, err)
	}

	if err := mgr.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if mgr.Snapshot().Running {
		t.Fatal("expected running=false after Stop")
	}
}
