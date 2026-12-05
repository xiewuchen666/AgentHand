//go:build windows

// Package admincore provisions the Windows user's separately authorized local core.
package admincore

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	adminDirectory = "AgentHand Admin"
	cliName        = "agenthand-cli.exe"
	hostName       = "agenthand-admin-host.exe"
	publicFolder   = "O:BAG:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FRFX;;;BU)"
	privateFolder  = "O:BAG:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	programFile    = "O:BAG:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FRFX;;;BU)"
)

type installation struct {
	sid  string
	root string
	dir  string
	exe  string
	host string
}

func currentInstallation() (installation, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return installation{}, err
	}
	programFiles, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return installation{}, err
	}
	sid := user.User.Sid.String()
	root := filepath.Join(programFiles, adminDirectory)
	dir := filepath.Join(root, sid)
	return installation{sid: sid, root: root, dir: dir, exe: filepath.Join(dir, cliName), host: filepath.Join(dir, hostName)}, nil
}

// IsElevated reports the Windows process token state.
func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// InstalledProcess reports whether exe is the scheduled component.
func InstalledProcess(exe string) bool {
	install, err := currentInstallation()
	return err == nil && strings.EqualFold(exe, install.exe)
}

// ApplyEnrollment is called only by the command that the user explicitly elevated.
func ApplyEnrollment(expectedSID string, enable bool) error {
	install, err := currentInstallation()
	if err != nil {
		return err
	}
	if !IsElevated() || install.sid != expectedSID {
		return errors.New("请由当前登录的 Windows 管理员账户确认 UAC")
	}
	if !enable {
		_, err := install.task("remove")
		return err
	}

	source, err := os.Executable()
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Base(source), cliName) || InstalledProcess(source) {
		return errors.New("请从 AgentHand 桌面安装包启用本机管理员核心")
	}
	if err := ensureProtectedDirectory(install.root, publicFolder); err != nil {
		return err
	}
	if err := ensureProtectedDirectory(install.dir, publicFolder); err != nil {
		return err
	}
	entry, err := install.task("entry")
	if err != nil {
		return err
	}
	if entry == "host" {
		return nil
	}
	if entry == "absent" {
		if err := install.copyProgram(source, install.exe); err != nil {
			return err
		}
	}
	if err := requireProtectedPath(install.exe, programFile); err != nil {
		return err
	}
	if err := install.copyProgram(filepath.Join(filepath.Dir(source), hostName), install.host); err != nil {
		return err
	}
	_, err = install.task("register")
	return err
}

// PrepareRuntime returns a protected profile for the scheduled executable.
func PrepareRuntime() (profile, pipe string, err error) {
	install, err := currentInstallation()
	if err != nil {
		return "", "", err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", "", err
	}
	if !IsElevated() || !strings.EqualFold(exe, install.exe) {
		return "", "", errors.New("本机管理员核心必须由已授权的 AgentHand 计划任务运行")
	}
	if err := requireProtectedPath(install.root, publicFolder); err != nil {
		return "", "", err
	}
	if err := requireProtectedPath(install.dir, publicFolder); err != nil {
		return "", "", err
	}
	if err := requireProtectedPath(exe, programFile); err != nil {
		return "", "", err
	}
	profile = filepath.Join(install.dir, "profile")
	if err := ensureProtectedDirectory(profile, privateFolder); err != nil {
		return "", "", err
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return "", "", err
	}
	temp := filepath.Join(profile, "tmp")
	if err := ensureProtectedDirectory(temp, privateFolder); err != nil {
		return "", "", err
	}
	os.Clearenv()
	for _, kv := range append(systemEnvironment(system), "USERPROFILE="+profile, "TEMP="+temp, "TMP="+temp) {
		key, value, _ := strings.Cut(kv, "=")
		if err := os.Setenv(key, value); err != nil {
			return "", "", err
		}
	}
	return profile, install.pipe(), nil
}

func (i installation) pipe() string {
	return `\\.\pipe\AgentHand.Admin.` + i.sid
}

func ensureProtectedDirectory(path, sddl string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	descriptor, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	attributes := windows.SecurityAttributes{
		Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: descriptor,
	}
	if err := windows.CreateDirectory(name, &attributes); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return fmt.Errorf("创建受保护目录 %s: %w", path, err)
	}
	return requireProtectedPath(path, sddl)
}

func requireProtectedPath(path, sddl string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	attributes, err := windows.GetFileAttributes(name)
	if err != nil {
		return fmt.Errorf("读取安装路径 %s: %w", path, err)
	}
	if attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("管理员组件不支持重定向路径 %s", path)
	}
	const info = windows.OWNER_SECURITY_INFORMATION | windows.GROUP_SECURITY_INFORMATION | windows.DACL_SECURITY_INFORMATION
	got, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, info)
	if err != nil {
		return err
	}
	want, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	// NTFS may mark the protected DACL as auto-inherited even with no inherited ACEs.
	canonical := func(s string) string { return strings.Replace(s, "D:PAI", "D:P", 1) }
	if canonical(got.String()) != canonical(want.String()) {
		return fmt.Errorf("管理员组件路径的所有者或权限与预期不符：%s", path)
	}
	return nil
}

func (i installation) copyProgram(source, destination string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(i.dir, "agenthand-admin-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, copyErr := io.Copy(tmp, in)
	if err := errors.Join(copyErr, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString(programFile)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	group, _, err := sd.Group()
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	const info = windows.OWNER_SECURITY_INFORMATION | windows.GROUP_SECURITY_INFORMATION |
		windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION
	if err := windows.SetNamedSecurityInfo(tmp.Name(), windows.SE_FILE_OBJECT, info, owner, group, dacl, nil); err != nil {
		return err
	}
	if err := requireProtectedPath(tmp.Name(), programFile); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), destination); err != nil {
		return fmt.Errorf("更新管理员组件 %s: %w", filepath.Base(destination), err)
	}
	return nil
}
