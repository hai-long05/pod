package main

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const (
	rootfsDir     = "var/lib/pod/rootfs"
	hostrootfsDir = "hostrootfs"
	alpineURL     = "https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/x86_64/alpine-minirootfs-3.25.1-x86_64.tar.gz"
)

func main() {
	switch os.Args[1] {
	case "run":
		run()
	case "child":
		child()
	case "version":
		fmt.Println("pod version 0.1.0")
	case "help":
		fmt.Println("Usage: pod <command> [args]")
		fmt.Println("Commands:")
		fmt.Println("  run <command> [args]   Run a command in a new container")
		fmt.Println("  version                Show the version of pod")
		fmt.Println("  help                   Show this help message")
	default:
		panic("unknown command: " + os.Args[1] + "\nUse 'pod help' for usage.")
	}
}

func run() {
	cmd := exec.Command("/proc/self/exe", append([]string{"child"}, os.Args[2:]...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUTS | syscall.CLONE_NEWPID | syscall.CLONE_NEWNS,
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	if err := setupRootfs(); err != nil {
		fmt.Printf("setting up rootfs: %v", err)
		os.Exit(1)
	}

	if err := cmd.Run(); err != nil {
		fmt.Printf("running command: %v", err)
		os.Exit(1)
	}
}

func child() {
	if err := syscall.Sethostname([]byte("container")); err != nil {
		fmt.Printf("setting hostname: %v", err)
		os.Exit(1)
	}
	if err := mount(); err != nil {
		fmt.Printf("mounting filesystems: %v", err)
		os.Exit(1)
	}

	cmd := exec.Command(os.Args[2], os.Args[3:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	if err := cmd.Run(); err != nil {
		fmt.Printf("running command: %v", err)
		os.Exit(1)
	}
}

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
	if err := syscall.Mount("proc", "proc", "proc", 0, ""); err != nil {
		return err
	}

	return nil
}

func setupRootfs() error {
	if _, err := os.Stat(rootfsDir); os.IsNotExist(err) {
		if err := os.MkdirAll(rootfsDir, 0o700); err != nil {
			return fmt.Errorf("creating rootfs directory: %w", err)
		}
		imagePath := "alpine.tar.gz"
		if err := download(alpineURL, imagePath); err != nil {
			return fmt.Errorf("downloading alpine image: %w", err)
		}
		if err := extract(imagePath, rootfsDir); err != nil {
			return fmt.Errorf("extracting alpine image: %w", err)
		}
		if err := os.Remove(imagePath); err != nil {
			return fmt.Errorf("removing alpine image: %w", err)
		}
	}

	return nil
}

func download(imageURL, dest string) error {
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()

	resp, err := http.Get(imageURL)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s image: %s", imageURL, resp.Status)
	}

	_, err = io.Copy(out, resp.Body)
	if err != nil {
		return err
	}
	return nil
}

func extract(imagePath, dest string) error {
	file, err := os.Open(imagePath)
	if err != nil {
		return err
	}
	gzr, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer func() { _ = gzr.Close() }()

	tr := tar.NewReader(gzr)

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		target := filepath.Join(dest, header.Name)
		mode := header.FileInfo().Mode()

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			if err := os.Chmod(target, mode); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := writeFile(target, tr, mode); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.Symlink(header.Linkname, target); err != nil {
				return err
			}
		case tar.TypeLink:
			if err := os.Link(filepath.Join(dest, header.Linkname), target); err != nil {
				return err
			}
		default:
			return fmt.Errorf("extracting %s: unknown type: %v", header.Name, header.Typeflag)
		}
	}

	return nil
}

func writeFile(path string, r io.Reader, mod os.FileMode) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	if _, err := io.Copy(f, r); err != nil {
		return err
	}

	if err := os.Chmod(path, mod); err != nil {
		return err
	}

	return nil
}
