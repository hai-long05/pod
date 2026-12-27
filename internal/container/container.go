package container

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	RootDir       = "/var/lib/pod"
	hostrootfsDir = "hostrootfs"
	path          = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	alpineURL     = "https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/x86_64/alpine-minirootfs-3.25.1-x86_64.tar.gz"
)

type RuntimeConfig struct {
	Command     []string `json:"command"`
	ContainerID string   `json:"containerId"`
}

func Run(args []string) error {
	containerID := generateContainerID()
	if err := prepare(containerID); err != nil {
		return fmt.Errorf("preparing container: %w", err)
	}

	cmd := exec.Command("/proc/self/exe", append([]string{"child"})...)
	cmd.SysProcAttr = &unix.SysProcAttr{
		Cloneflags: unix.CLONE_NEWUTS | unix.CLONE_NEWPID | unix.CLONE_NEWNS | unix.CLONE_NEWNET | unix.CLONE_NEWIPC,
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	runtimeCfg := RuntimeConfig{Command: args, ContainerID: containerID}
	return run(cmd, runtimeCfg)
}

func Child() error {
	f := os.NewFile(3, "pod container")
	var runtimeCfg RuntimeConfig
	if err := json.UnmarshalRead(f, &runtimeCfg); err != nil {
		return fmt.Errorf("unmarschal configs: %w", err)
	}
	if err := unix.Sethostname([]byte(runtimeCfg.ContainerID[:12])); err != nil {
		return fmt.Errorf("setting hostname: %w", err)
	}
	if err := setupRootfs(runtimeCfg.ContainerID); err != nil {
		return fmt.Errorf("setting up rootfs: %w", err)

	}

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
	r, w, _ := os.Pipe()
	cmd.ExtraFiles = []*os.File{r}
	r.Close()
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := json.MarshalWrite(w, runtimeCfg); err != nil {
		return err
	}
	w.Close()
	err := cmd.Wait()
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
