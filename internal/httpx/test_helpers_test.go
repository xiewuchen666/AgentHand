package httpx

import (
	"agenthand/internal/config"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func testConfig(t *testing.T) config.Config {
	t.Helper()
	root := t.TempDir()
	cfg := config.Config{AgentHandDefaultDir: root, AgentHandHome: filepath.Join(root, ".agenthand")}
	if err := cfg.Normalize(); err != nil {
		t.Fatalf("Normalize() error = %v", err)
	}
	return cfg
}

func newLocalRuntimeRequest(method, target string, body io.Reader) *http.Request {
	request := httptest.NewRequest(method, target, body)
	request.Host = "127.0.0.1:8765"
	request.RemoteAddr = "127.0.0.1:54321"
	return request
}
