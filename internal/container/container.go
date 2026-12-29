package container

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/hai-long05/pod/internal/image"
	"golang.org/x/sys/unix"
)

const (
	rootDir     = "/var/lib/pod"
	cgroupDir   = "/sys/fs/cgroup"
	defaultPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
)

type RuntimeConfig struct {
	Command     []string `json:"command"`
	ContainerID string   `json:"containerId"`
	ImageLayers []string `json:"imageLayers"`
	Env         []string `json:"env"`
	WorkingDir  string   `json:"workingDir"`
}

func Run(args []string, cgroupCfg CgroupConfigs) error {
	containerID := generateContainerID()
	cgroupContainerDir := filepath.Join(cgroupDir, containerID)
	defer func() {
		containerDir := filepath.Join(rootDir, "containers", containerID)
		if err := os.RemoveAll(containerDir); err != nil {
			fmt.Fprintf(os.Stderr, "removing container dir: %v \n", err)
		}
		if err := os.RemoveAll(cgroupContainerDir); err != nil {
			fmt.Fprintf(os.Stderr, "removing cgroup dir: %v \n", err)
		}
	}()
	if err := prepare(containerID, cgroupCfg); err != nil {
		return fmt.Errorf("preparing container: %w", err)
	}
	img, err := image.Lookup(args[0])
	if err != nil {
		return fmt.Errorf("lookup image: %w", err)
	}

	cgroup, err := os.Open(cgroupContainerDir)
	if err != nil {
		return fmt.Errorf("opening cgroup dir: %w", err)
	}
	defer cgroup.Close()
	cmd := exec.Command("/proc/self/exe", "child")
	cmd.SysProcAttr = &unix.SysProcAttr{
		Cloneflags:  unix.CLONE_NEWUTS | unix.CLONE_NEWPID | unix.CLONE_NEWNS | unix.CLONE_NEWNET | unix.CLONE_NEWIPC | unix.CLONE_NEWCGROUP,
		UseCgroupFD: true,
		CgroupFD:    int(cgroup.Fd()),
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	command := args[1:]
	if len(command) == 0 {
		command = img.Config.Cmd
	}
	command = append(img.Config.Entrypoint, command...)
	if len(command) == 0 {
		return fmt.Errorf("no command provided")
	}
	runtimeCfg := RuntimeConfig{Command: command, ContainerID: containerID, ImageLayers: img.Layers, Env: img.Config.Env, WorkingDir: img.Config.WorkingDir}
	return run(cmd, runtimeCfg)
}

func Child() error {
	f := os.NewFile(3, "pod container")
	var runtimeCfg RuntimeConfig
	if err := json.UnmarshalRead(f, &runtimeCfg); err != nil {
		return fmt.Errorf("unmarschal configs: %w", err)
	}
	_ = f.Close()

	if err := unix.Sethostname([]byte(runtimeCfg.ContainerID[:12])); err != nil {
		return fmt.Errorf("setting hostname: %w", err)
	}
	if err := setupRootfs(runtimeCfg.ContainerID, runtimeCfg.ImageLayers); err != nil {
		return fmt.Errorf("setting up rootfs: %w", err)
	}

	workingDir := runtimeCfg.WorkingDir
	if workingDir == "" {
		workingDir = "/"
	}
	if err := os.Chdir(workingDir); err != nil {
		return fmt.Errorf("change to working dir: %w", err)
	}

	if err := setupEnv(runtimeCfg.Env); err != nil {
		return fmt.Errorf("setting up environment: %w", err)
	}
	bin, err := exec.LookPath(runtimeCfg.Command[0])
	if err != nil {
		return commandError(err)
	}

	return commandError(fmt.Errorf("exec %s: %w", bin, unix.Exec(bin, runtimeCfg.Command, os.Environ())))
}

func run(cmd *exec.Cmd, runtimeCfg RuntimeConfig) error {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, unix.SIGTERM, unix.SIGINT)
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd.ExtraFiles = []*os.File{r}

	if err := cmd.Start(); err != nil {
		return err
	}
	_ = r.Close()
	go func(cmd *exec.Cmd, sigChan chan os.Signal) {
		sigintCount := 0
		for sig := range sigChan {
			switch sig {
			case unix.SIGTERM:
				_ = cmd.Process.Signal(sig)
			case unix.SIGINT:
				if sigintCount > 0 {
					_ = cmd.Process.Kill()
				}
				sigintCount++
			}
		}
	}(cmd, sigChan)

	if err := json.MarshalWrite(w, runtimeCfg); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	_ = w.Close()

	err = cmd.Wait()
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return fmt.Errorf("starting container: %w", err)
	}
	if ws, ok := exitErr.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return &exitError{code: exitSignalBase + int(ws.Signal())}
	}
	return &exitError{code: exitErr.ExitCode()}
}

func setupEnv(imageEnv []string) error {
	defaults := []string{
		"PATH=" + defaultPath,
		"HOME=/root",
		"TERM=" + os.Getenv("TERM"),
	}
	os.Clearenv()

	for _, entry := range slices.Concat(defaults, imageEnv) {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("setting %s: %w", key, err)
		}
	}
	return nil
}
