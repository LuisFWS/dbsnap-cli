package main

import (
	"os"

	"github.com/luisf/dbs/internal/cli"
)

func main() {
	if err := cli.NewRootCommand("dev").Execute(); err != nil {
		os.Exit(1)
	}
}
