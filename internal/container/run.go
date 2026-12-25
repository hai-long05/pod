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
	containerPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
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
		fatalf(125, "setting hostname: %v", err)
	}
	if err := mount(); err != nil {
		fatalf(125, "mounting filesystems: %v", err)
	}

	if err := os.Setenv("PATH", containerPath); err != nil {
		fatalf(125, "setting PATH: %v", err)
	}
	bin, err := exec.LookPath(os.Args[2])
	if err != nil {
		fatalf(execErrorCode(err), "running command: %v", err)
	}
	env := []string{
		"PATH=" + containerPath,
		"HOME=/root",
		"TERM=" + os.Getenv("TERM"),
	}

	err = syscall.Exec(bin, os.Args[2:], env)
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
