package container

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func Run() {
	cmd := exec.Command("/proc/self/exe", append([]string{"child"}, os.Args[2:]...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUTS | syscall.CLONE_NEWPID | syscall.CLONE_NEWNS,
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	if err := setupRootfs(); err != nil {
		fmt.Printf("setting up rootfs: %v", err)
		os.Exit(1)
	}

	err := cmd.Run()
	code, ok := exitCode(err)
	if !ok {
		fmt.Fprintf(os.Stderr, "running command: %v", err)
		os.Exit(127)
	}

	os.Exit(code)
}

func Child() {
	if err := syscall.Sethostname([]byte("container")); err != nil {
		fmt.Fprintf(os.Stderr, "setting hostname: %v", err)
		os.Exit(1)
	}
	if err := mount(); err != nil {
		fmt.Printf("mounting filesystems: %v", err)
		os.Exit(1)
	}

	cmd := exec.Command(os.Args[2], os.Args[3:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	err := cmd.Run()
	code, ok := exitCode(err)
	if !ok {
		fmt.Fprintf(os.Stderr, "running command: %v\n", err)
		os.Exit(127)
	}
	os.Exit(code)
}

func exitCode(err error) (code int, ok bool) {
	if err == nil {
		return 0, true
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return 0, false
	}
	if ws, isWS := exitErr.Sys().(syscall.WaitStatus); isWS && ws.Signaled() {
		return 128 + int(ws.Signal()), true
	}
	return exitErr.ExitCode(), true
}
