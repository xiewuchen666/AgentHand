package tunnel

import (
	"strings"
	"testing"

	"agenthand/internal/config"
)

func TestBuildArgsQuickAndNamed(t *testing.T) {
	mgr := NewManager(t.TempDir())

	quickArgs, quickURL, err := mgr.buildArgs(config.Config{TunnelMode: config.TunnelModeQuick}, "http://127.0.0.1:8765")
	if err != nil {
		t.Fatalf("quick buildArgs failed: %v", err)
	}
	if quickURL != "" {
		t.Fatalf("expected empty expectedPublicURL for quick mode, got %q", quickURL)
	}
	joined := strings.Join(quickArgs, " ")
	if !strings.Contains(joined, "tunnel --no-autoupdate --url http://127.0.0.1:8765") {
		t.Fatalf("unexpected quick args: %s", joined)
	}

	if _, _, err := mgr.buildArgs(config.Config{TunnelMode: config.TunnelModeNamed}, "http://127.0.0.1:8765"); err == nil {
		t.Fatal("expected error for named tunnel without token")
	}

	namedArgs, namedURL, err := mgr.buildArgs(config.Config{
		TunnelMode:      config.TunnelModeNamed,
		TunnelToken:     "tok_123",
		TunnelPublicURL: "https://hand.example.com",
	}, "http://127.0.0.1:8765")
	if err != nil {
		t.Fatalf("named buildArgs failed: %v", err)
	}
	if namedURL != "https://hand.example.com" {
		t.Fatalf("expected public URL, got %q", namedURL)
	}
	if !strings.Contains(strings.Join(namedArgs, " "), "run --token tok_123") {
		t.Fatalf("unexpected named args: %v", namedArgs)
	}
}

func TestScanQuickURL(t *testing.T) {
	ch := make(chan string, 1)
	sample := "2026-11-30 INF |  https://gentle-river-42.trycloudflare.com  |\n"
	scanQuickURL(strings.NewReader(sample), ch)
	select {
	case got := <-ch:
		if got != "https://gentle-river-42.trycloudflare.com" {
			t.Fatalf("unexpected URL: %q", got)
		}
	default:
		t.Fatal("expected URL to be parsed")
	}
}
