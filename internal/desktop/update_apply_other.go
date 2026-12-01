//go:build !windows && !darwin

package desktop

import (
	"context"
	"errors"
)

func resolvePlatformReleaseAsset(_ string) (string, bool) {
	return "", false
}

func validateAutoUpdateTarget() error {
	return errors.New("当前系统暂不支持应用内自动更新，请前往 GitHub 手动下载。")
}

func prepareAndScheduleUpdate(_ context.Context, _, _, _ string) error {
	return errors.New("当前系统暂不支持应用内自动更新，请前往 GitHub 手动下载。")
}
