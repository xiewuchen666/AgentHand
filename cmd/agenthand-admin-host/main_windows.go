//go:build windows

package main

import (
	"fmt"
	"os"

	"agenthand/internal/admincore"
)

func main() {
	code, err := admincore.RunHost()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}
