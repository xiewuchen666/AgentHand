package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"agenthand/cmd/agenthand/internal/logx"
	"agenthand/internal/app"
	"agenthand/internal/config"
	"agenthand/internal/httpx"
	"agenthand/internal/mcp"
	"agenthand/internal/startupdiag"
	"agenthand/internal/tunnel"
)

func runServer(ctx context.Context, args []string, stderr io.Writer) error {
	serverConfigStartedAt := time.Now()
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("agenthand", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(stderr, "用法：")
		fmt.Fprintln(stderr, "  agenthand [服务参数]")
		fmt.Fprintln(stderr, "  agenthand --version")
		fmt.Fprintln(stderr, "  agenthand version [--json]")
		fmt.Fprintln(stderr, "  agenthand tunnel [--mode quick|named] [--token <TOKEN>] [--port <PORT>]")
		fmt.Fprintln(stderr, "\n服务参数：")
		flags.PrintDefaults()
	}
	flags.StringVar(&cfg.Host, "host", cfg.Host, "HTTP bind host")
	flags.IntVar(&cfg.Port, "port", cfg.Port, "HTTP bind port")
	flags.StringVar(&cfg.LogLevel, "log-level", cfg.LogLevel, "log level: debug, info, warn, error")
	flags.BoolVar(&cfg.BrowserEnabled, "browser-enabled", cfg.BrowserEnabled, "expose optional browser automation tools")
	flags.StringVar(&cfg.BrowserExecutablePath, "browser-executable-path", cfg.BrowserExecutablePath, "optional absolute Chrome, Chromium, or Edge executable path")
	flags.StringVar(&cfg.BrowserCDPURL, "browser-cdp-url", cfg.BrowserCDPURL, "optional existing Chromium CDP endpoint to attach")
	flags.BoolVar(&cfg.BrowserReuseExistingCDP, "browser-reuse-existing-cdp", cfg.BrowserReuseExistingCDP, "discover and reuse a unique local existing CDP browser before launching one")
	flags.BoolVar(&cfg.Stdio, "stdio", cfg.Stdio, "serve JSON-RPC over stdio")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("未知命令或参数：%s", flags.Arg(0))
	}
	if err := cfg.Normalize(); err != nil {
		return err
	}
	if err := cfg.ValidateAuth(); err != nil {
		return err
	}
	logx.Setup(cfg.LogLevel, stderr)
	startupdiag.Log(slog.Default(), "core", "server_config", serverConfigStartedAt)

	slog.Info(
		"server starting",
		"agenthand_home", cfg.AgentHandHome,
		"agenthand_default_dir", cfg.AgentHandDefaultDir,
		"path_model", config.PathModel,
		"host", cfg.Host,
		"port", cfg.Port,
		"stdio", cfg.Stdio,
		"log_level", cfg.LogLevel,
		"browser_enabled", cfg.BrowserEnabled,
		"tunnel_mode", cfg.TunnelMode,
	)

	runtimeInitStartedAt := time.Now()
	runtime, err := app.NewRuntime(cfg)
	if err != nil {
		startupdiag.Log(slog.Default(), "core", "runtime_init", runtimeInitStartedAt, slog.String("result", "error"))
		return err
	}
	startupdiag.Log(slog.Default(), "core", "runtime_init", runtimeInitStartedAt, slog.String("result", "ok"))
	defer func() {
		if err := runtime.Close(); err != nil {
			slog.Warn("runtime close failed", "error", err)
		}
	}()

	server := mcp.NewServer(runtime, cfg)
	if cfg.Stdio {
		return serveStdio(ctx, server)
	}

	var tunnelMgr *tunnel.Manager
	if cfg.TunnelMode != config.TunnelModeNone {
		tunnelMgr = tunnel.NewManager(cfg.AgentHandHome)
		status, tunnelErr := tunnelMgr.Start(ctx, cfg)
		if tunnelErr != nil {
			slog.Warn("cloudflare tunnel failed to start; continuing with local HTTP server", "mode", cfg.TunnelMode, "error", tunnelErr)
		} else {
			slog.Info("cloudflare tunnel started", "mode", status.Mode, "public_url", status.PublicURL)
			if cfg.OAuthServerURL == "" && status.PublicURL != "" {
				cfg.OAuthServerURL = status.PublicURL
			}
		}
		defer func() {
			if err := tunnelMgr.Stop(); err != nil {
				slog.Warn("cloudflare tunnel stop failed", "error", err)
			}
		}()
	}

	return httpx.Serve(ctx, server, runtime, cfg)
}

func serveStdio(ctx context.Context, server *mcp.Server) error {
	done := make(chan error, 1)
	go func() { done <- server.ServeStdio(os.Stdin, os.Stdout) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return nil
	}
}
