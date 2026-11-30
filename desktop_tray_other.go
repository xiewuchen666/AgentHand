//go:build !windows && !darwin

package main

func startSystemTray(_ bool, _, _, _ func()) func() {
	return func() {}
}

func activateNativeWindow() {}
