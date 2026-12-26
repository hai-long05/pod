package container

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"golang.org/x/sys/unix"
)

const (
	RootDir       = "/var/lib/pod"
	hostrootfsDir = "hostrootfs"
	path          = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	alpineURL     = "https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/x86_64/alpine-minirootfs-3.25.1-x86_64.tar.gz"
)

func Run(args []string) error {
	containerID := generateContainerID()
	if err := prepare(containerID); err != nil {
		return fmt.Errorf("preparing container: %w", err)
	}

	cmd := exec.Command("/proc/self/exe", append([]string{"child", containerID}, args...)...)
	cmd.SysProcAttr = &unix.SysProcAttr{
		Cloneflags: unix.CLONE_NEWUTS | unix.CLONE_NEWPID | unix.CLONE_NEWNS | unix.CLONE_NEWNET | unix.CLONE_NEWIPC,
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	return run(cmd)
}

func Child(containerID string, args []string) error {
	if err := unix.Sethostname([]byte(containerID[:12])); err != nil {
		return fmt.Errorf("setting hostname: %w", err)
	}
	if err := setupRootfs(containerID); err != nil {
		return fmt.Errorf("setting up rootfs: %w", err)

	}

	if err := os.Setenv("PATH", path); err != nil {
		return fmt.Errorf("setting PATH: %w", err)
	}
	bin, err := exec.LookPath(args[0])
	if err != nil {
		return commandError(err)
	}
	env := []string{
		"PATH=" + path,
		"HOME=/root",
		"TERM=" + os.Getenv("TERM"),
	}

	return commandError(fmt.Errorf("exec %s: %w", bin, unix.Exec(bin, args, env)))
}

func run(cmd *exec.Cmd) error {
	err := cmd.Run()
	if err == nil {
		return nil
	}

	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return fmt.Errorf("starting container: %w", err)
	}

	if ws, ok := exitErr.Sys().(unix.WaitStatus); ok && ws.Signaled() {
		return &exitError{code: exitSignalBase + int(ws.Signal())}
	}
	return &exitError{code: exitErr.ExitCode()}
}
