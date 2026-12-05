//go:build !windows

package main

import (
	"context"
	"io"
)

func runAdminCommand(_ context.Context, _ []string, _, _ io.Writer) (bool, error) {
	return false, nil
}
