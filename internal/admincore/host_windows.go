//go:build windows

package admincore

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"agenthand/internal/process"
	"golang.org/x/sys/windows"
)

// RunHost is the stable, no-console entry point for the administrator task.
func RunHost() (int, error) {
	install, err := currentInstallation()
	if err != nil {
		return 1, err
	}
	self, err := os.Executable()
	if err != nil {
		return 1, err
	}
	if !IsElevated() || !strings.EqualFold(self, install.host) {
		return 1, errors.New("管理员宿主必须从受保护的安装目录以管理员权限运行")
	}
	for _, path := range []string{install.root, install.dir} {
		if err := requireProtectedPath(path, publicFolder); err != nil {
			return 1, err
		}
	}
	for _, path := range []string{install.host, install.exe} {
		if err := requireProtectedPath(path, programFile); err != nil {
			return 1, err
		}
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return 1, err
	}
	command := exec.Command(install.exe, "admin-serve")
	command.Dir = install.dir
	command.Env = systemEnvironment(system)
	process.Configure(command)
	if err := command.Start(); err != nil {
		return 1, fmt.Errorf("启动本机管理员核心: %w", err)
	}
	controller, err := process.Attach(command)
	if err != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		return 1, fmt.Errorf("管理管理员核心进程树: %w", err)
	}
	defer controller.Close()
	if err := command.Wait(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), nil
		}
		return 1, err
	}
	return 0, nil
}
