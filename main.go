package main

import (
	"runtime/debug"

	"github.com/matsuren/jqcompletion/app"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	info, ok := debug.ReadBuildInfo()
	isGoInstall := ok && version == "dev" && info.Main.Version != "" && info.Main.Version != "(devel)"
	if isGoInstall {
		version = info.Main.Version
	}
	app.Main(version, commit, date)
}
