//go:build !windows && !darwin

package desktop

// IsAutoStartEnabled 在非 Win/Mac 平台上默认返回 false。
func IsAutoStartEnabled() (bool, error) { return false, nil }

// SetAutoStart 在非 Win/Mac 平台上不执行操作。
func SetAutoStart(_ bool) error { return nil }
