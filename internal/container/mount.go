package container

import (
	"os"
	"path/filepath"
	"syscall"
)

const (
	rootfsDir     = "/var/lib/pod/rootfs"
	hostrootfsDir = "hostrootfs"
)

func mount() error {
	if err := syscall.Mount("", "/", "", syscall.MS_PRIVATE|syscall.MS_REC, ""); err != nil {
		return err
	}
	if err := syscall.Mount(rootfsDir, rootfsDir, "", syscall.MS_BIND|syscall.MS_REC, ""); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(rootfsDir, hostrootfsDir), 0o700); err != nil {
		return err
	}
	if err := syscall.PivotRoot(rootfsDir, filepath.Join(rootfsDir, hostrootfsDir)); err != nil {
		return err
	}
	if err := os.Chdir("/"); err != nil {
		return err
	}
	if err := syscall.Unmount(filepath.Join("/", hostrootfsDir), syscall.MNT_DETACH); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join("/", hostrootfsDir)); err != nil {
		return err
	}
	if err := syscall.Mount("proc", "/proc", "proc", 0, ""); err != nil {
		return err
	}

	return nil
}
