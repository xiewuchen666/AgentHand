package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	mcpclient "agenthand/internal/mcp/client"
	"agenthand/internal/mcp/oauthclient"
)

const mcpOAuthCallbackPath = "/oauth/mcp/callback"

func (r *Runtime) configureMCPOAuthCallbacks() error {
	if r == nil || r.dynamicMCP == nil {
		return nil
	}
	if redirectURL, ok := localMCPOAuthCallback(r.cfg.Host, r.cfg.Port, r.cfg.Stdio); ok {
		if err := r.dynamicMCP.SetOAuthCallback(oauthclient.CallbackOption{
			ID:          oauthclient.CallbackLocal,
			Label:       "在 AgentHand 所在设备授权",
			RedirectURL: redirectURL,
		}); err != nil {
			return fmt.Errorf("configure local MCP OAuth callback: %w", err)
		}
	}

	if publicURL, ok := publicAgentHandOAuthCallback(r.cfg.OAuthServerURL); ok {
		if err := r.dynamicMCP.SetOAuthCallback(oauthclient.CallbackOption{
			ID:          oauthclient.CallbackAgentHand,
			Label:       "通过 AgentHand 公网地址授权",
			RedirectURL: publicURL,
		}); err != nil {
			return fmt.Errorf("configure public MCP OAuth callback: %w", err)
		}
	}
	return nil
}

func localMCPOAuthCallback(bindHost string, port int, stdio bool) (string, bool) {
	if stdio || port < 1 || port > 65535 {
		return "", false
	}
	host := strings.TrimSpace(strings.Trim(strings.TrimSpace(bindHost), "[]"))
	switch {
	case host == "" || host == "0.0.0.0":
		host = "127.0.0.1"
	case host == "::":
		host = "::1"
	case strings.EqualFold(host, "localhost"):
		host = "localhost"
	default:
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return "", false
		}
	}
	return (&url.URL{Scheme: "http", Host: net.JoinHostPort(host, fmt.Sprintf("%d", port)), Path: mcpOAuthCallbackPath}).String(), true
}

func publicAgentHandOAuthCallback(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	if u.Path != "" && u.Path != "/" {
		return "", false
	}
	if isLoopbackOAuthHost(u.Hostname()) {
		return "", false
	}
	u.Path = mcpOAuthCallbackPath
	u.RawPath = ""
	return u.String(), true
}

func (r *Runtime) RuntimeMCPOAuthCallback(_ context.Context, result oauthclient.CallbackResult) error {
	if r == nil || r.dynamicMCP == nil {
		return &ToolError{Code: "MCP_AUTH_UNSUPPORTED", Message: "Remote MCP OAuth is unavailable", Category: "not_found"}
	}
	if err := r.dynamicMCP.DeliverOAuthCallback(result); err != nil {
		var mcpErr *mcpclient.Error
		if errors.As(err, &mcpErr) {
			category := "auth"
			if mcpErr.Code == "MCP_AUTH_STATE_MISMATCH" || mcpErr.Code == "MCP_AUTH_CALLBACK_INVALID" {
				category = "validation"
			}
			return toolErrorCause(mcpErr.Code, mcpErr.Message, category, mcpErr.Details, err)
		}
		return toolErrorCause("MCP_AUTH_FAILED", "deliver Remote MCP OAuth callback", "auth", nil, err)
	}
	return nil
}

func isLoopbackOAuthHost(host string) bool {
	if strings.EqualFold(strings.TrimSpace(host), "localhost") {
		return true
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	return ip != nil && ip.IsLoopback()
}
