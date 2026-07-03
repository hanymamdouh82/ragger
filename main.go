package main

import (
	"github.com/hanymamdouh82/ragger/cmd"
)

// Injected at build time by ldflags
var (
	Version   = "dev"
	Commit    = "none"
	BuildDate = "unknown"
)

func main() {
	cmd.SetVersion(Version, Commit, BuildDate)
	cmd.Execute()
}
