package tunnel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"agenthand/internal/config"
)

func TestBuildArgsQuickAndNamed(t *testing.T) {
	mgr := NewManager(t.TempDir())

	quickArgs, quickURL, quickToken, err := mgr.buildArgs(config.Config{TunnelMode: config.TunnelModeQuick}, "http://127.0.0.1:8765", nil, "", 20245)
	if err != nil {
		t.Fatalf("quick buildArgs failed: %v", err)
	}
	if quickURL != "" || quickToken != "" {
		t.Fatalf("expected empty expectedPublicURL/token for quick mode, got %q / %q", quickURL, quickToken)
	}
	joined := strings.Join(quickArgs, " ")
	if !strings.Contains(joined, "tunnel --no-autoupdate --metrics 127.0.0.1:20245 --protocol auto --url http://127.0.0.1:8765") {
		t.Fatalf("unexpected quick args: %s", joined)
	}

	if _, _, _, err := mgr.buildArgs(config.Config{TunnelMode: config.TunnelModeNamed}, "http://127.0.0.1:8765", nil, "", 0); err == nil {
		t.Fatal("expected error for named tunnel without token")
	}

	namedArgs, namedURL, namedToken, err := mgr.buildArgs(config.Config{
		TunnelMode:      config.TunnelModeNamed,
		TunnelToken:     "cloudflared.exe service install tok_123",
		TunnelPublicURL: "https://hand.example.com",
	}, "http://127.0.0.1:8765", []string{"198.41.192.227:7844", "198.41.200.13:7844"}, "192.168.31.103", 20246)
	if err != nil {
		t.Fatalf("named buildArgs failed: %v", err)
	}
	if namedURL != "https://hand.example.com" {
		t.Fatalf("expected public URL, got %q", namedURL)
	}
	if namedToken != "tok_123" {
		t.Fatalf("expected sanitized token tok_123, got %q", namedToken)
	}
	namedJoined := strings.Join(namedArgs, " ")
	if !strings.Contains(namedJoined, "--metrics 127.0.0.1:20246 --protocol auto --edge-bind-address 192.168.31.103 --edge 198.41.192.227:7844 --edge 198.41.200.13:7844 run") {
		t.Fatalf("unexpected named args: %s", namedJoined)
	}
	if strings.Contains(namedJoined, "tok_123") {
		t.Fatalf("token must be passed via env instead of argv: %s", namedJoined)
	}
}

func TestSanitizeTunnelToken(t *testing.T) {
	cases := map[string]string{
		"eyJabc":                                     "eyJabc",
		"cloudflared.exe service install eyJabc123":  "eyJabc123",
		"cloudflared tunnel run --token eyJabc456":   "eyJabc456",
		`cloudflared tunnel run --token="eyJabc789"`: "eyJabc789",
		"  eyJtrim  ":                                "eyJtrim",
	}
	for input, want := range cases {
		if got := SanitizeTunnelToken(input); got != want {
			t.Fatalf("SanitizeTunnelToken(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestProbeCloudflaredReadyURL(t *testing.T) {
	readySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":200,"readyConnections":4,"connectorId":"abc"}`))
	}))
	defer readySrv.Close()

	notReadySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"status":503,"readyConnections":0,"connectorId":"abc"}`))
	}))
	defer notReadySrv.Close()

	client := newLoopbackProbeClient()
	n, err := probeCloudflaredReadyURL(context.Background(), client, readySrv.URL)
	if err != nil || n != 4 {
		t.Fatalf("expected readyConnections=4, got %d (err=%v)", n, err)
	}
	n, err = probeCloudflaredReadyURL(context.Background(), client, notReadySrv.URL)
	if err != nil || n != 0 {
		t.Fatalf("expected readyConnections=0 for 503, got %d (err=%v)", n, err)
	}
}

func TestIsFatalTunnelError(t *testing.T) {
	if !isFatalTunnelError("Provided Tunnel token is not valid.") {
		t.Fatal("invalid token must be treated as fatal")
	}
	if isFatalTunnelError("Failed to dial a quic connection: timeout") {
		t.Fatal("transient network timeout must be retryable")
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

func TestRealTunnelWithAutoBypass(t *testing.T) {
	if os.Getenv("AGENTHAND_TEST_REAL_TUNNEL") != "1" {
		t.Skip("set AGENTHAND_TEST_REAL_TUNNEL=1 to run live Cloudflare tunnel test")
	}
	cfg, err := config.FromEnv()
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if err := cfg.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	mgr := NewManager(cfg.AgentHandHome)
	st, err := mgr.Start(ctx, cfg)
	if err != nil {
		t.Fatalf("Start failed: %v (status=%+v)", err, st)
	}
	defer mgr.Stop()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		cur := mgr.Status()
		t.Logf("running=%v connected=%v ready_conns=%d err=%q", cur.Running, cur.Connected, cur.ReadyConnections, cur.LastError)
		if cur.Connected && cur.ReadyConnections > 0 {
			t.Log("SUCCESS: Connected to Cloudflare edge with verified /ready probe!")
			return
		}
		if !cur.Running {
			t.Fatalf("tunnel exited: %+v", cur)
		}
		time.Sleep(2 * time.Second)
	}
	t.Fatalf("timed out waiting for Connected=true: %+v", mgr.Status())
}
