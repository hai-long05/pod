package container

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

type mnt struct {
	source, target, fstype string
	flags                  uintptr
	data                   string
}

type devNode struct {
	path string
	mode uint32
	dev  int
}

type devSymlink struct {
	oldname, newname string
}

func mount(containerID string) error {
	if err := syscall.Mount("", "/", "", syscall.MS_PRIVATE|syscall.MS_REC, ""); err != nil {
		return fmt.Errorf("making / private: %w", err)
	}
	if err := mountOverlay(containerID); err != nil {
		return err
	}
	containerPath := filepath.Join(PodRootDir, "containers", containerID, "merged")

	mounts := []mnt{
		{"proc", "proc", "proc", syscall.MS_NOSUID | syscall.MS_NOEXEC | syscall.MS_NODEV, ""},
		{"sysfs", "sys", "sysfs", syscall.MS_NOSUID | syscall.MS_NOEXEC | syscall.MS_NODEV | syscall.MS_RDONLY, ""},
		{"tmpfs", "dev", "tmpfs", syscall.MS_NOSUID | syscall.MS_STRICTATIME, "mode=755"},
	}
	for _, m := range mounts {
		if err := syscall.Mount(m.source, filepath.Join(containerPath, m.target), m.fstype, m.flags, m.data); err != nil {
			return fmt.Errorf("mounting /%s: %w", m.target, err)
		}
	}
	if err := setupDev(containerID); err != nil {
		return fmt.Errorf("setting up dev nodes: %w", err)
	}

	oldRoot := filepath.Join(containerPath, hostrootfsDir)
	if err := os.MkdirAll(oldRoot, 0o700); err != nil {
		return fmt.Errorf("creating old root dir: %w", err)
	}
	if err := syscall.PivotRoot(containerPath, oldRoot); err != nil {
		return fmt.Errorf("pivot_root: %w", err)
	}
	if err := os.Chdir("/"); err != nil {
		return fmt.Errorf("chdir /: %w", err)
	}
	if err := syscall.Unmount("/"+hostrootfsDir, syscall.MNT_DETACH); err != nil {
		return fmt.Errorf("unmounting old root: %w", err)
	}
	if err := os.Remove("/" + hostrootfsDir); err != nil {
		return fmt.Errorf("removing old root dir: %w", err)
	}
	return nil
}

func mountOverlay(containerID string) error {
	containerPath := filepath.Join(PodRootDir, "containers", containerID)
	mergedPath := filepath.Join(containerPath, "merged")
	if err := os.MkdirAll(mergedPath, 0o700); err != nil {
		return err
	}

	lower := filepath.Join(PodRootDir, "layers", "alpine")
	upper := filepath.Join(containerPath, "upper")
	work := filepath.Join(containerPath, "work")
	opts := fmt.Sprintf("lowerdir=%s,upperdir=%s,workdir=%s", lower, upper, work)
	if err := syscall.Mount("overlay", mergedPath, "overlay", syscall.MS_NODEV, opts); err != nil {
		return fmt.Errorf("mount overlay (%s): %w", opts, err)
	}

	return nil
}

func setupDev(containerID string) error {
	devNodes := []devNode{
		{"/dev/null", 0o666 | syscall.S_IFCHR, int((1 << 8) | 3)},
		{"/dev/zero", 0o666 | syscall.S_IFCHR, int((1 << 8) | 5)},
		{"/dev/full", 0o666 | syscall.S_IFCHR, int((1 << 8) | 7)},
		{"/dev/random", 0o666 | syscall.S_IFCHR, int((1 << 8) | 8)},
		{"/dev/urandom", 0o666 | syscall.S_IFCHR, int((1 << 8) | 9)},
		{"/dev/tty", 0o666 | syscall.S_IFCHR, int((5 << 8))},
	}

	containerPath := filepath.Join(PodRootDir, "containers", containerID, "merged")
	for _, node := range devNodes {
		path := filepath.Join(containerPath, node.path)
		if err := syscall.Mknod(path, node.mode, node.dev); err != nil {
			return fmt.Errorf("creating %s: %w", node.path, err)
		}
		if err := os.Chmod(path, 0o666); err != nil {
			return fmt.Errorf("chmod %s: %w", path, err)
		}
	}

	devSymlinks := []devSymlink{
		{"/proc/self/fd", "/dev/fd"},
		{"/proc/self/fd/0", "/dev/stdin"},
		{"/proc/self/fd/1", "/dev/stdout"},
		{"/proc/self/fd/2", "/dev/stderr"},
	}
	for _, link := range devSymlinks {
		newPath := filepath.Join(containerPath, link.newname)
		if err := os.Symlink(link.oldname, newPath); err != nil {
			return fmt.Errorf("creating symlink %s -> %s: %w", newPath, link.oldname, err)
		}
	}

	return nil
}
