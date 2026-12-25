package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/hai-long05/pod/internal/container"
	"github.com/spf13/cobra"
)

var podCmd = &cobra.Command{
	Use:     "pod",
	Short:   "A simple container runtime",
	Long:    "Pod is a simple container runtime that uses Linux namespaces and cgroups to isolate processes.",
	Version: "0.1.0",
	Run: func(cmd *cobra.Command, args []string) {
		if err := cmd.Help(); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	},
}

var runCmd = &cobra.Command{
	Use:   "run [flags] <command> [args]",
	Short: "Run a command in a new container",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return errors.New("missing command to run")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		container.Run(args)
	},
}

var childCmd = &cobra.Command{
	Use:                "child <command> [args]",
	Short:              "Run a command in the child process",
	DisableFlagParsing: true,
	PreRun: func(cmd *cobra.Command, args []string) {
		if os.Getpid() != 1 {
			fmt.Fprintf(os.Stderr, "child process should have PID 1, got %d", os.Getpid())
			os.Exit(1)
		}
	},
	Run: func(cmd *cobra.Command, args []string) {
		container.Child()
	},
}

func Execute() error {
	runCmd.Flags().SetInterspersed(false)

	podCmd.AddCommand(runCmd, childCmd)
	return podCmd.Execute()
}
