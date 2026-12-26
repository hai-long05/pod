package container

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"syscall"
)

const (
	PodRootDir    = "/var/lib/pod"
	hostrootfsDir = "hostrootfs"
	path          = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	alpineURL     = "https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/x86_64/alpine-minirootfs-3.25.1-x86_64.tar.gz"
)

func Run(args []string) {
	containerID := generateContainerID()
	if err := setup(containerID); err != nil {
		fatalf(125, "setting up rootfs: %v", err)
	}

	cmd := exec.Command("/proc/self/exe", append([]string{"child", containerID}, args...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUTS | syscall.CLONE_NEWPID | syscall.CLONE_NEWNS | syscall.CLONE_NEWNET | syscall.CLONE_NEWIPC,
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	code, ok := exitCode(err)
	if !ok {
		fatalf(125, "running command: %v", err)
	}

	os.Exit(code)
}

func Child() {
	containerID := os.Args[2]
	if err := syscall.Sethostname([]byte(containerID[:12])); err != nil {
		fatalf(125, "setting hostname: %v", err)
	}
	if err := mount(containerID); err != nil {
		fatalf(125, "mounting filesystems: %v", err)
	}

	if err := os.Setenv("PATH", path); err != nil {
		fatalf(125, "setting PATH: %v", err)
	}
	bin, err := exec.LookPath(os.Args[3])
	if err != nil {
		fatalf(execErrorCode(err), "running command: %v", err)
	}
	env := []string{
		"PATH=" + path,
		"HOME=/root",
		"TERM=" + os.Getenv("TERM"),
	}

	err = syscall.Exec(bin, os.Args[3:], env)
	code := execErrorCode(err)
	fatalf(code, "running command: %v", err)
}

func generateContainerID() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}
