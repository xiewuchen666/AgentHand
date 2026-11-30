//go:build !windows && !darwin

package desktop

import (
	"errors"
	"os"
)

func IsProcessElevated() bool { return os.Geteuid() == 0 }

func GetPermissionSnapshot() PermissionSnapshot {
	return PermissionSnapshot{Platform: "other", IsElevated: IsProcessElevated()}
}

func RelaunchWithAdminMode(_ bool) (bool, error) {
	return false, errors.New("当前平台不支持图形化提权切换。")
}

func OpenSystemPermissionPane(_ string) error {
	return errors.New("当前平台不支持打开系统隐私面板。")
}
