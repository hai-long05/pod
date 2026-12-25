package main

import (
	"os"

	"github.com/hai-long05/pod/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		os.Exit(125)
	}
}
