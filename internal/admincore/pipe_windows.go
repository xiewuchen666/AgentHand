//go:build windows

package admincore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// Listen accepts only local clients with an enabled Administrators group.
func Listen(pipe string) (net.Listener, error) {
	if !IsElevated() {
		return nil, errors.New("管理员核心缺少管理员令牌")
	}
	return winio.ListenPipe(pipe, &winio.PipeConfig{
		SecurityDescriptor: "O:BAG:BAD:P(A;;GA;;;SY)(A;;GA;;;BA)S:(ML;;NRNW;;;HI)",
		MessageMode:        true,
	})
}

// ConfirmClient additionally binds the pipe to the current interactive user.
func ConfirmClient(conn net.Conn) error {
	install, err := currentInstallation()
	if err != nil {
		return err
	}
	var pid uint32
	if err := windows.GetNamedPipeClientProcessId(windows.Handle(conn.(interface{ Fd() uintptr }).Fd()), &pid); err != nil {
		return err
	}
	return confirmPeer(pid, install.sid, "")
}

// Connect forwards STDIO only to the protected administrator process.
func Connect(ctx context.Context, in io.Reader, out io.Writer) error {
	if !IsElevated() {
		return errors.New("仅本机已提权的 Windows 客户端可以连接管理员核心")
	}
	install, err := currentInstallation()
	if err != nil {
		return err
	}
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := dialReadyPipe(dialCtx, install.pipe())
	if err != nil {
		return fmt.Errorf("无法连接管理员核心，请检查 AgentHand 权限页: %w", err)
	}
	defer conn.Close()
	var pid uint32
	if err := windows.GetNamedPipeServerProcessId(windows.Handle(conn.(interface{ Fd() uintptr }).Fd()), &pid); err != nil {
		return err
	}
	if err := confirmPeer(pid, install.sid, install.exe); err != nil {
		return err
	}

	inputDone := make(chan error, 1)
	outputDone := make(chan error, 1)
	go func() {
		_, err := io.Copy(conn, in)
		if err == nil {
			err = conn.(interface{ CloseWrite() error }).CloseWrite()
		}
		inputDone <- err
	}()
	go func() {
		_, err := io.Copy(out, conn)
		outputDone <- err
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-inputDone:
			if err != nil {
				return err
			}
		case err := <-outputDone:
			return err
		}
	}
}

func dialReadyPipe(ctx context.Context, path string) (net.Conn, error) {
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		conn, err := winio.DialPipeContext(ctx, path)
		if !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return conn, err
		}
		// The scheduler reports its process as running before the MCP pipe opens.
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

func confirmPeer(pid uint32, sid, expectedExe string) error {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process)
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	if !token.IsElevated() || user.User.Sid.String() != sid {
		return errors.New("管理员管道仅限同一用户的本机管理员进程")
	}
	if expectedExe != "" {
		name := make([]uint16, 32768)
		length := uint32(len(name))
		if err := windows.QueryFullProcessImageName(process, 0, &name[0], &length); err != nil {
			return err
		}
		if !strings.EqualFold(windows.UTF16ToString(name[:length]), expectedExe) {
			return errors.New("管理员管道服务端不是已安装的 AgentHand 核心")
		}
	}
	return nil
}
