package image

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	whiteoutPrefix = ".wh."
	opaqueMarker   = ".wh..wh..opq"
)

func extract(archive, dest string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	gzr, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer func() { _ = gzr.Close() }()

	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	tr := tar.NewReader(gzr)

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		if err := entry(root, tr, header); err != nil {
			return err
		}
	}

	return nil
}

func entry(root *os.Root, r io.Reader, header *tar.Header) error {
	mode := header.FileInfo().Mode()

	switch header.Typeflag {
	case tar.TypeDir:
		if err := root.MkdirAll(header.Name, 0o755); err != nil {
			return err
		}
		if err := root.Chown(header.Name, header.Uid, header.Gid); err != nil {
			return err
		}
		return root.Chmod(header.Name, mode)

	case tar.TypeReg:
		dir, base := path.Dir(header.Name), path.Base(header.Name)
		if base == opaqueMarker {
			return markOpaque(root, dir)
		}
		if name, ok := strings.CutPrefix(base, whiteoutPrefix); ok {
			return createWhiteout(root, dir, name)
		}

		return writeFile(root, header.Name, r, mode, header.Uid, header.Gid)

	case tar.TypeSymlink:
		if err := root.Symlink(header.Linkname, header.Name); err != nil {
			return err
		}
		return root.Lchown(header.Name, header.Uid, header.Gid)

	case tar.TypeLink:
		return root.Link(header.Linkname, header.Name)

	default:
		return fmt.Errorf("unknown type: %v", header.Typeflag)
	}
}

func markOpaque(root *os.Root, dir string) error {
	d, err := root.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()

	return unix.Fsetxattr(int(d.Fd()), "trusted.overlay.opaque", []byte("y"), 0)
}

func createWhiteout(root *os.Root, dir, name string) error {
	d, err := root.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()

	return unix.Mknodat(int(d.Fd()), name, unix.S_IFCHR, 0)
}

func writeFile(root *os.Root, path string, r io.Reader, mod os.FileMode, uid, gid int) error {
	f, err := root.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	if _, err := io.Copy(f, r); err != nil {
		return err
	}
	if err := root.Chown(path, uid, gid); err != nil {
		return err
	}
	if err := root.Chmod(path, mod); err != nil {
		return err
	}

	return nil
}
