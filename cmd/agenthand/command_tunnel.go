package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"agenthand/internal/config"
	"agenthand/internal/tunnel"
)

func runTunnelCommand(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("agenthand tunnel", flag.ContinueOnError)
	flags.SetOutput(stderr)
	modeRaw := flags.String("mode", "", "tunnel mode: quick or named")
	token := flags.String("token", "", "Cloudflare named tunnel token")
	publicURL := flags.String("public-url", "", "optional public URL for named tunnel")
	port := flags.Int("port", 0, "local AgentHand HTTP port")
	jsonOut := flags.Bool("json", false, "output status as JSON")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	if strings.TrimSpace(*modeRaw) != "" {
		parsedMode, parseErr := config.ParseTunnelMode(*modeRaw)
		if parseErr != nil {
			return parseErr
		}
		cfg.TunnelMode = parsedMode
	}
	if cfg.TunnelMode == config.TunnelModeNone {
		cfg.TunnelMode = config.TunnelModeQuick
	}
	if strings.TrimSpace(*token) != "" {
		cfg.TunnelToken = strings.TrimSpace(*token)
	}
	if strings.TrimSpace(*publicURL) != "" {
		cfg.TunnelPublicURL = strings.TrimSpace(*publicURL)
	}
	if *port > 0 {
		cfg.Port = *port
	}
	if err := cfg.Normalize(); err != nil {
		return err
	}

	manager := tunnel.NewManager(cfg.AgentHandHome)
	status, err := manager.Start(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() { _ = manager.Stop() }()

	if *jsonOut {
		_ = json.NewEncoder(stdout).Encode(status)
	} else {
		fmt.Fprintf(stdout, "AgentHand Tunnel (%s) 已启动 -> %s\n", status.Mode, status.PublicURL)
	}
	<-ctx.Done()
	return nil
}
