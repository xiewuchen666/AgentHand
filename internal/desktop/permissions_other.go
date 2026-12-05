//go:build !windows && !darwin

package desktop

import (
	"context"
	"errors"
	"os"
)

func IsProcessElevated() bool { return os.Geteuid() == 0 }

func GetPermissionSnapshot() PermissionSnapshot {
	return PermissionSnapshot{Platform: "other", IsElevated: IsProcessElevated()}
}

func SetAdminMode(_ bool) error {
	return errors.New("当前平台不支持本机管理员核心。")
}

func WatchAdminMode(context.Context) {}

func OpenSystemPermissionPane(_ string) error {
	return errors.New("当前平台不支持打开系统隐私面板。")
}
