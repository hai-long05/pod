package container

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/hai-long05/pod/internal/image"
	"golang.org/x/sys/unix"
)

const (
	RootDir   = "/var/lib/pod"
	alpineURL = "https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/x86_64/alpine-minirootfs-3.25.1-x86_64.tar.gz"
)

type RuntimeConfig struct {
	Command      []string `json:"command"`
	ContainerID  string   `json:"containerId"`
	ImageDigests []string `json:"imageDigest"`
}

func Run(args []string) error {
	containerID := generateContainerID()
	defer func() {
		containerDir := filepath.Join(RootDir, "containers", containerID)
		if err := os.RemoveAll(containerDir); err != nil {
			fmt.Fprintf(os.Stderr, "pod: removing container dir: %v \n", err)
		}
	}()
	if err := prepare(containerID); err != nil {
		return fmt.Errorf("preparing container: %w", err)
	}
	imageDigests, err := image.Lookup(args[0])
	if err != nil {
		return fmt.Errorf("Lookup image: %w", err)
	}

	cmd := exec.Command("/proc/self/exe", "child")
	cmd.SysProcAttr = &unix.SysProcAttr{
		Cloneflags: unix.CLONE_NEWUTS | unix.CLONE_NEWPID | unix.CLONE_NEWNS | unix.CLONE_NEWNET | unix.CLONE_NEWIPC,
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	runtimeCfg := RuntimeConfig{Command: args[1:], ContainerID: containerID, ImageDigests: imageDigests}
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
	if err := setupRootfs(runtimeCfg.ContainerID, runtimeCfg.ImageDigests); err != nil {
		return fmt.Errorf("setting up rootfs: %w", err)
	}
	path := "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	if err := os.Setenv("PATH", path); err != nil {
		return fmt.Errorf("setting PATH: %w", err)
	}
	bin, err := exec.LookPath(runtimeCfg.Command[0])
	if err != nil {
		return commandError(err)
	}
	env := []string{
		"PATH=" + path,
		"HOME=/root",
		"TERM=" + os.Getenv("TERM"),
	}

	return commandError(fmt.Errorf("exec %s: %w", bin, unix.Exec(bin, runtimeCfg.Command, env)))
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
