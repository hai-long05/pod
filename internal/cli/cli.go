package cli

import (
	"fmt"
	"os"

	"github.com/hai-long05/pod/internal/container"
	"github.com/hai-long05/pod/internal/image"
	"github.com/spf13/cobra"
)

type Resource struct {
	name         string
	defaultValue string
}

var resources = [3]Resource{{name: "memory", defaultValue: "64m"}, {name: "pids-limit", defaultValue: "20"}}

var podCmd = &cobra.Command{
	Use:           "pod",
	Short:         "A simple container runtime",
	Long:          "Pod is a simple container runtime that uses Linux namespaces and cgroups to isolate processes.",
	Version:       "0.1.0",
	SilenceErrors: true,
	SilenceUsage:  true,
	Run: func(cmd *cobra.Command, args []string) {
		if err := cmd.Help(); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	},
}

var childCmd = &cobra.Command{
	Use:                "child <image> [args]",
	Hidden:             true,
	DisableFlagParsing: true,
	PreRun: func(cmd *cobra.Command, args []string) {
		if os.Getpid() != 1 {
			fmt.Fprintf(os.Stderr, "child process should have PID 1, got %d", os.Getpid())
			os.Exit(1)
		}
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		return container.Child()
	},
}

var runCmd = &cobra.Command{
	Use:   "run [flags] <image> <command> [args]",
	Short: "Run a command in a new container",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		memory, err := cmd.Flags().GetString("memory")
		if err != nil {
			fmt.Fprintf(os.Stderr, "memory invalid")
			os.Exit(1)
		}
		cpus, err := cmd.Flags().GetFloat64("cpus")
		if err != nil {
			fmt.Fprintf(os.Stderr, "cpus invalid")
			os.Exit(1)
		}
		pidLimits, err := cmd.Flags().GetString("pids-limit")
		if err != nil {
			fmt.Fprintf(os.Stderr, "pids-limit invalid")
			os.Exit(1)
		}

		return container.Run(args, container.CgroupConfigs{
			Memory:    memory,
			CPUS:      cpus,
			PidLimits: pidLimits,
		})
	},
}

var pullCmd = &cobra.Command{
	Use:   "pull <image>",
	Short: "Pull the specified image",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return image.Pull(args[0])
	},
}

var listImagesCmd = &cobra.Command{
	Use:   "images",
	Short: "List all local images",
	RunE: func(cmd *cobra.Command, args []string) error {
		images, err := image.ListImages()
		if err != nil {
			return err
		}
		for _, img := range images {
			fmt.Fprintln(cmd.OutOrStdout(), img)
		}

		return nil
	},
}

var removeImageCmd = &cobra.Command{
	Use:   "rmi <image>",
	Short: "Remove the specified image",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return image.RemoveImage(args[0])
	},
}

func Execute() error {
	runCmd.Flags().SetInterspersed(false)
	for _, r := range resources {
		runCmd.Flags().String(r.name, r.defaultValue, r.name+" limit of container")
	}
	runCmd.Flags().Float64("cpus", 0.5, "cpus liimit of container")

	podCmd.AddCommand(childCmd, runCmd, pullCmd, listImagesCmd, removeImageCmd)
	return podCmd.Execute()
}
