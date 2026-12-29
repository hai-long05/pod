package container

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

func setupRootfs(containerID string, imageLayers []string) error {
	if err := unix.Mount("", "/", "", unix.MS_PRIVATE|unix.MS_REC, ""); err != nil {
		return fmt.Errorf("making / private: %w", err)
	}

	rootfs, err := mountOverlayRootfs(containerID, imageLayers)
	if err != nil {
		return err
	}
	if err := mountSystemDirs(rootfs); err != nil {
		return err
	}
	if err := populateDev(rootfs); err != nil {
		return fmt.Errorf("setting up dev nodes: %w", err)
	}

	return pivotRoot(rootfs)
}

func mountOverlayRootfs(containerID string, imageLayers []string) (string, error) {
	containerDir := filepath.Join(rootDir, "containers", containerID)
	upperDir := filepath.Join(containerDir, "upper")
	workDir := filepath.Join(containerDir, "work")
	rootfs := filepath.Join(containerDir, "merged")

	var lowerDirs []string
	for _, d := range imageLayers {
		dir := filepath.Join(rootDir, "layers", d)
		lowerDirs = append(lowerDirs, dir)
	}
	slices.Reverse(lowerDirs)

	opts := fmt.Sprintf("lowerdir=%s,upperdir=%s,workdir=%s", strings.Join(lowerDirs, ":"), upperDir, workDir)
	if err := unix.Mount("overlay", rootfs, "overlay", unix.MS_NODEV, opts); err != nil {
		return "", fmt.Errorf("mount overlay (%s): %w", opts, err)
	}

	return rootfs, nil
}

func mountSystemDirs(rootfs string) error {
	mounts := []struct {
		source, target, fstype string
		flags                  uintptr
		data                   string
	}{
		{"proc", "proc", "proc", unix.MS_NOSUID | unix.MS_NOEXEC | unix.MS_NODEV, ""},
		{"sysfs", "sys", "sysfs", unix.MS_NOSUID | unix.MS_NOEXEC | unix.MS_NODEV | unix.MS_RDONLY, ""},
		{"tmpfs", "dev", "tmpfs", unix.MS_NOSUID | unix.MS_STRICTATIME, "mode=755"},
	}
	for _, m := range mounts {
		target := filepath.Join(rootfs, m.target)
		if _, err := os.Stat(target); errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(target, 0o700); err != nil {
				return err
			}
		}
		if err := unix.Mount(m.source, filepath.Join(rootfs, m.target), m.fstype, m.flags, m.data); err != nil {
			return fmt.Errorf("mounting /%s: %w", m.target, err)
		}
	}

	return nil
}

func populateDev(rootfs string) error {
	devDir := filepath.Join(rootfs, "dev")
	nodes := []struct {
		name         string
		major, minor uint32
	}{
		{"null", 1, 3},
		{"zero", 1, 5},
		{"full", 1, 7},
		{"random", 1, 8},
		{"urandom", 1, 9},
		{"tty", 5, 0},
	}
	for _, n := range nodes {
		path := filepath.Join(devDir, n.name)
		if err := unix.Mknod(path, unix.S_IFCHR|0o666, int(unix.Mkdev(n.major, n.minor))); err != nil {
			return fmt.Errorf("mknod %s: %w", path, err)
		}
		if err := os.Chmod(path, 0o666); err != nil {
			return err
		}
	}

	links := []struct{ name, target string }{
		{"fd", "/proc/self/fd"},
		{"stdin", "/proc/self/fd/0"},
		{"stdout", "/proc/self/fd/1"},
		{"stderr", "/proc/self/fd/2"},
	}
	for _, l := range links {
		if err := os.Symlink(l.target, filepath.Join(devDir, l.name)); err != nil {
			return err
		}
	}

	return nil
}

func pivotRoot(rootfs string) error {
	if err := os.Chdir(rootfs); err != nil {
		return err
	}
	if err := unix.PivotRoot(".", "."); err != nil {
		return fmt.Errorf("pivot_root: %w", err)
	}
	if err := unix.Unmount(".", unix.MNT_DETACH); err != nil {
		return fmt.Errorf("unmounting old root: %w", err)
	}
	return os.Chdir("/")
}
