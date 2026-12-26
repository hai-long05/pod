package main

import (
	"github.com/hai-long05/pod/internal/cli"
	"github.com/hai-long05/pod/internal/container"
)

func main() {
	container.Exit(cli.Execute())
}
