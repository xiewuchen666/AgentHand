//go:build !windows && !darwin

package main

func startSystemTray(_, _, _ func()) func() {
	return func() {}
}

func activateNativeWindow() {}
