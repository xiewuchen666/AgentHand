//go:build windows

package admincore

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed task_windows.ps1
var taskScript string

type Status struct {
	Configured bool
	Running    bool
	Disabled   bool
	Legacy     bool
}

// ReadStatus checks the registered task rather than the desktop process token.
func ReadStatus() (Status, error) {
	return taskStatus("status")
}

// Resume starts the approved component if configured. An existing instance is reused.
func Resume() (Status, error) {
	return taskStatus("start")
}

// Watch keeps the existing administrator task available while the desktop is open.
func Watch(ctx context.Context) {
	for ctx.Err() == nil {
		install, err := currentInstallation()
		if err == nil {
			_, err = install.runTask(ctx, "watch")
		}
		if ctx.Err() != nil {
			return
		}
		slog.Warn("administrator core monitor exited", "error", err)
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
		timer.Stop()
	}
}

func taskStatus(action string) (Status, error) {
	install, err := currentInstallation()
	if err != nil {
		return Status{}, err
	}
	state, err := install.task(action)
	if err != nil {
		return Status{}, err
	}
	legacy := strings.HasPrefix(state, "legacy-")
	switch strings.TrimPrefix(state, "legacy-") {
	case "absent":
		return Status{}, nil
	case "stopped":
		return Status{Configured: true, Legacy: legacy}, nil
	case "disabled":
		return Status{Configured: true, Disabled: true, Legacy: legacy}, nil
	case "running":
		return Status{Configured: true, Running: true, Legacy: legacy}, nil
	default:
		return Status{}, fmt.Errorf("未知的管理员核心任务状态：%q", state)
	}
}

// SetMode modifies admin enrollment only after Windows grants elevation.
func SetMode(enabled bool) error {
	install, err := currentInstallation()
	if err != nil {
		return err
	}
	state, err := ReadStatus()
	if err != nil {
		return err
	}
	if state.Configured != enabled || enabled && state.Legacy {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		cli := filepath.Join(filepath.Dir(exe), cliName)
		action := "admin-enroll"
		if !enabled {
			action = "admin-revoke"
		}
		if err := runWithConsent(cli, action+" "+install.sid); err != nil {
			return err
		}
	}
	if enabled {
		state, err := Resume()
		if err != nil {
			return err
		}
		if !state.Running {
			return errors.New("已授权，但管理员核心没有启动")
		}
	}
	return nil
}

func (i installation) task(action string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return i.runTask(ctx, action)
}

func (i installation) runTask(ctx context.Context, action string) (string, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	program := filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")
	script := utf16.Encode([]rune(taskScript))
	data := make([]byte, len(script)*2)
	for n, unit := range script {
		binary.LittleEndian.PutUint16(data[n*2:], unit)
	}
	cmd := exec.CommandContext(ctx, program, "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(data))
	cmd.Dir = system
	cmd.Env = append(systemEnvironment(system),
		"AGENTHAND_TASK_ACTION="+action,
		"AGENTHAND_TASK_SID="+i.sid,
		"AGENTHAND_TASK_EXE="+i.exe,
		"AGENTHAND_TASK_HOST="+i.host,
		"AGENTHAND_TASK_PARENT_PID="+strconv.Itoa(os.Getpid()),
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	output, err := cmd.Output()
	if err != nil {
		var failed *exec.ExitError
		if errors.As(err, &failed) {
			return "", fmt.Errorf("Windows 管理员核心任务 %s 失败: %w (%s)", action, err, strings.TrimSpace(string(failed.Stderr)))
		}
		return "", fmt.Errorf("Windows 管理员核心任务 %s 失败: %w", action, err)
	}
	return strings.TrimSpace(string(output)), nil
}

func systemEnvironment(system string) []string {
	root := filepath.Dir(system)
	return []string{
		"SystemRoot=" + root,
		"WINDIR=" + root,
		"ComSpec=" + filepath.Join(system, "cmd.exe"),
		"PATH=" + system + ";" + filepath.Join(system, "WindowsPowerShell", "v1.0"),
		"PATHEXT=.COM;.EXE;.BAT;.CMD",
		"PSModulePath=" + filepath.Join(system, "WindowsPowerShell", "v1.0", "Modules"),
	}
}

type shellExecuteInfo struct {
	size, mask                        uint32
	window                            windows.Handle
	verb, file, parameters, directory *uint16
	show                              int32
	instance                          windows.Handle
	idList                            uintptr
	class                             *uint16
	classKey                          windows.Handle
	hotKey                            uint32
	icon, process                     windows.Handle
}

func runWithConsent(exe, parameters string) error {
	if _, err := os.Stat(exe); err != nil {
		return fmt.Errorf("找不到随 AgentHand Windows 包分发的 CLI: %w", err)
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	directory, err := windows.UTF16PtrFromString(filepath.Dir(exe))
	if err != nil {
		return err
	}
	verb := windows.StringToUTF16Ptr("runas")
	args := windows.StringToUTF16Ptr(parameters)
	info := shellExecuteInfo{
		size: uint32(unsafe.Sizeof(shellExecuteInfo{})), mask: 0x40 | 0x100,
		verb: verb, file: file, parameters: args, directory: directory,
	}
	shell := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")
	ok, _, callErr := shell.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		if errors.Is(callErr, windows.ERROR_CANCELLED) {
			return errors.New("已取消管理员权限授权")
		}
		return fmt.Errorf("无法启动 Windows 管理员授权: %w", callErr)
	}
	if info.process == 0 {
		return errors.New("Windows 未返回管理员授权进程")
	}
	defer windows.CloseHandle(info.process)
	wait, err := windows.WaitForSingleObject(info.process, 120000)
	if err != nil {
		return err
	}
	if wait != windows.WAIT_OBJECT_0 {
		return errors.New("等待 Windows 管理员授权超时，请重新打开权限页确认状态")
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.process, &code); err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("管理员核心配置失败（退出码 %d），请确认是当前登录用户批准 UAC", code)
	}
	return nil
}
