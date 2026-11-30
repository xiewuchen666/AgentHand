//go:build windows

package atomicfile

import (
	"os"

	"agenthand/internal/fs/securepath"
)

func secureWrittenFile(path string, _ os.FileMode) error {
	return securepath.EnsurePrivate(path)
}
