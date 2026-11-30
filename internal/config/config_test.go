package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigNormalizeAndPersist(t *testing.T) {
	home := filepath.Join(t.TempDir(), ".agenthand")
	defaultDir := filepath.Join(t.TempDir(), "AgentHand")

	cfg := Default()
	cfg.AgentHandHome = home
	cfg.AgentHandDefaultDir = defaultDir
	cfg.Port = 9090
	cfg.BrowserEnabled = true
	cfg.TunnelMode = TunnelModeQuick

	if err := SavePersisted(cfg); err != nil {
		t.Fatalf("SavePersisted failed: %v", err)
	}

	loaded, err := LoadPersisted(home)
	if err != nil {
		t.Fatalf("LoadPersisted failed: %v", err)
	}
	if loaded.Port != 9090 || !loaded.BrowserEnabled || loaded.TunnelMode != TunnelModeQuick {
		t.Fatalf("loaded config mismatch: %+v", loaded)
	}
}

func TestConfigFromEnvOverridesPersisted(t *testing.T) {
	home := filepath.Join(t.TempDir(), ".agenthand")
	defaultDir := filepath.Join(t.TempDir(), "AgentHand")

	cfg := Default()
	cfg.AgentHandHome = home
	cfg.AgentHandDefaultDir = defaultDir
	cfg.Port = 8765
	cfg.LogLevel = "info"
	if err := SavePersisted(cfg); err != nil {
		t.Fatalf("SavePersisted failed: %v", err)
	}

	t.Setenv("AGENTHAND_HOME", home)
	t.Setenv("AGENTHAND_PORT", "9876")
	t.Setenv("AGENTHAND_LOG_LEVEL", "debug")

	loaded, err := FromEnv()
	if err != nil {
		t.Fatalf("FromEnv failed: %v", err)
	}
	if loaded.Port != 9876 || loaded.LogLevel != "debug" {
		t.Fatalf("env override failed: %+v", loaded)
	}
}

func TestValidateAuthRequiresCredentialsOnNonLoopback(t *testing.T) {
	cfg := Default()
	cfg.Host = "0.0.0.0"
	if err := cfg.ValidateAuth(); err == nil {
		t.Fatal("expected error for non-loopback host without auth")
	}

	cfg.AuthToken = "secret-token"
	if err := cfg.ValidateAuth(); err != nil {
		t.Fatalf("unexpected error with bearer token: %v", err)
	}

	// 确保无多余文件干扰
	if _, err := os.Stat(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("unexpected file")
	}
}
