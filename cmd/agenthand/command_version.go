package main

import (
	"fmt"
	"io"

	"agenthand/internal/buildinfo"
)

func printVersion(out io.Writer) {
	info := buildinfo.Current()
	fmt.Fprintf(out, "AgentHand %s (commit %s, built %s)\n", info.Version, info.Commit, info.BuildDate)
}
