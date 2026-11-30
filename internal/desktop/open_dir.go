package desktop

import (
	"fmt"
	"os/exec"
	"runtime"
)

func openPathInFileManager(path string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer.exe", path).Start()
	case "darwin":
		return exec.Command("open", path).Start()
	default:
		return fmt.Errorf("unsupported platform for opening directory: %s", runtime.GOOS)
	}
}
