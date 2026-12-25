package container

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

const alpineURL = "https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/x86_64/alpine-minirootfs-3.25.1-x86_64.tar.gz"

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
