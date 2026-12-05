//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"

	"agenthand/internal/admincore"
	"agenthand/internal/app"
	"agenthand/internal/config"
	"agenthand/internal/fs/securepath"
	"agenthand/internal/mcp"
)

func runAdminCommand(ctx context.Context, args []string, input io.Reader, output io.Writer) (bool, error) {
	if len(args) == 1 {
		switch args[0] {
		case "admin-serve":
			return true, serveAdminCore(ctx)
		case "admin-connect":
			return true, admincore.Connect(ctx, input, output)
		}
	}
	if len(args) == 2 && (args[0] == "admin-enroll" || args[0] == "admin-revoke") {
		return true, admincore.ApplyEnrollment(args[1], args[0] == "admin-enroll")
	}
	exe, err := os.Executable()
	if err != nil {
		return true, err
	}
	if admincore.InstalledProcess(exe) || admincore.IsElevated() {
		return true, errors.New("Windows 公网和普通 MCP 运行需要普通权限；管理员操作请使用本机管理员核心")
	}
	return false, nil
}

func serveAdminCore(ctx context.Context) error {
	profile, pipe, err := admincore.PrepareRuntime()
	if err != nil {
		return err
	}
	securepath.UseAdministratorPaths()
	cfg := config.Default()
	cfg.AgentHandHome = profile
	cfg.AgentHandDefaultDir = filepath.Join(profile, "workspace")
	if err := cfg.Normalize(); err != nil {
		return err
	}
	runtime, err := app.NewRuntime(cfg)
	if err != nil {
		return err
	}
	defer runtime.Close()
	server := mcp.NewServer(runtime, cfg)
	listener, err := admincore.Listen(pipe)
	if err != nil {
		return err
	}
	defer listener.Close()

	var clients sync.Map
	var sessions sync.WaitGroup
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = listener.Close()
		case <-done:
		}
	}()
	defer func() {
		clients.Range(func(conn, _ any) bool {
			_ = conn.(net.Conn).Close()
			return true
		})
		sessions.Wait()
	}()

	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("accept administrator client: %w", err)
		}
		if err := admincore.ConfirmClient(conn); err != nil {
			_ = conn.Close()
			continue
		}
		clients.Store(conn, struct{}{})
		sessions.Add(1)
		go func() {
			defer sessions.Done()
			defer clients.Delete(conn)
			defer conn.Close()
			_ = server.ServeStdio(conn, conn)
		}()
	}
}
