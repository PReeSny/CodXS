package main

import (
	"os"

	"github.com/PReeSny/codxs/internal/cli"
)

var version = "0.8.0-rc.4"

func main() {
	app := cli.New(version)
	os.Exit(app.Run(installed(os.Args[1:])))
}
