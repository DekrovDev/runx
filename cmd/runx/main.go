package main

import (
	"os"

	"github.com/DekrovDev/runx/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], cli.DefaultDeps()))
}
