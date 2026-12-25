package main

import (
	"fmt"
	"os"

	"github.com/hai-long05/pod/internal/container"
)

func main() {
	switch os.Args[1] {
	case "run":
		container.Run()
	case "child":
		container.Child()
	case "version":
		fmt.Println("pod version 0.1.0")
	case "help":
		fmt.Println("Usage: pod <command> [args]")
		fmt.Println("Commands:")
		fmt.Println("  run <command> [args]   Run a command in a new container")
		fmt.Println("  version                Show the version of pod")
		fmt.Println("  help                   Show this help message")
	default:
		panic("unknown command: " + os.Args[1] + "\nUse 'pod help' for usage.")
	}
}
