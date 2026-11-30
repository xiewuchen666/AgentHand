package httpx

import (
	_ "embed"
	"html/template"
	"net/http"
	"runtime"
	"strings"

	"agenthand/internal/buildinfo"
	"agenthand/internal/config"
	"agenthand/internal/mcp"
	"agenthand/internal/runtimeapi"
)

const statusPageCSP = "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'"

//go:embed status_page.html
var statusPageHTML string

var statusPageTemplate = template.Must(template.New("status-page").Parse(statusPageHTML))

type statusPageData struct {
	Version        string
	System         string
	ToolCount      int
	BrowserEnabled bool
	AuthMode       string
	Endpoint       string
}

func statusPageHandler(server *mcp.Server, _ runtimeapi.Runtime, cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		authMode := "无认证（仅本机回环）"
		switch {
		case cfg.OAuthEnabled && cfg.AuthToken != "":
			authMode = "OAuth 2.0 + Bearer Token"
		case cfg.OAuthEnabled:
			authMode = "OAuth 2.0"
		case cfg.AuthToken != "":
			authMode = "Bearer Token"
		}
		endpoint := strings.TrimRight(requestPublicBaseURL(cfg, r), "/") + "/mcp"
		data := statusPageData{
			Version:        buildinfo.Version,
			System:         runtime.GOOS + "/" + runtime.GOARCH,
			ToolCount:      len(server.ToolNames()),
			BrowserEnabled: cfg.BrowserEnabled,
			AuthMode:       authMode,
			Endpoint:       endpoint,
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", statusPageCSP)
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		_ = statusPageTemplate.Execute(w, data)
	}
}
