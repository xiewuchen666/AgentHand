//go:build windows

package desktop

import (
	"context"
	"errors"

	"agenthand/internal/admincore"
)

func IsProcessElevated() bool { return admincore.IsElevated() }

func GetPermissionSnapshot() PermissionSnapshot {
	status, err := admincore.ReadStatus()
	snapshot := PermissionSnapshot{
		Platform:        "windows",
		AdminConfigured: status.Configured,
		AdminDisabled:   status.Disabled,
		AdminLegacy:     status.Legacy,
		IsElevated:      status.Running,
	}
	if err != nil {
		snapshot.AdminError = err.Error()
	}
	return snapshot
}

func SetAdminMode(enabled bool) error { return admincore.SetMode(enabled) }

func WatchAdminMode(ctx context.Context) { admincore.Watch(ctx) }

func OpenSystemPermissionPane(_ string) error {
	return errors.New("请通过 AgentHand 的权限页设置本机管理员核心")
}
