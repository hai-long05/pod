package container

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"syscall"
)

const (
	rootfsDir     = "/var/lib/pod/rootfs"
	hostrootfsDir = "hostrootfs"
	alpineURL     = "https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/x86_64/alpine-minirootfs-3.25.1-x86_64.tar.gz"
)

func Run(args []string) {
	cmd := exec.Command("/proc/self/exe", append([]string{"child"}, args...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUTS | syscall.CLONE_NEWPID | syscall.CLONE_NEWNS | syscall.CLONE_NEWNET | syscall.CLONE_NEWIPC,
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	if err := setupRootfs(rootfsDir); err != nil {
		fatalf(125, "setting up rootfs: %v", err)
	}

	err := cmd.Run()
	code, ok := exitCode(err)
	if !ok {
		fatalf(125, "running command: %v", err)
	}

	os.Exit(code)
}

func Child() {
	if err := syscall.Sethostname([]byte("container")); err != nil {
		code := execErrorCode(err)
		fatalf(code, "setting hostname: %v", err)
	}
	if err := mount(); err != nil {
		code := execErrorCode(err)
		fatalf(code, "mounting filesystems: %v", err)
	}

	cmd := exec.Command(os.Args[2], os.Args[3:]...)
	cmd.Env = []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=/root",
		"TERM=" + os.Getenv("TERM"),
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	err := syscall.Exec(cmd.Path, cmd.Args, cmd.Env)
	code := execErrorCode(err)
	fatalf(code, "running command: %v", err)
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

func execErrorCode(err error) int {
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		return 127
	}
	return 126
}

func fatalf(code int, format string, args ...any) {
	fmt.Fprintf(os.Stderr, "pod: "+format+"\n", args...)
	os.Exit(code)
}
