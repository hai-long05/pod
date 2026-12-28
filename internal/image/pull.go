package image

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/partial"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

const (
	rootDir = "/var/lib/pod"
)

var (
	blobDir = filepath.Join(rootDir, "blobs/sha256")
)

func Pull(image string) error {
	if err := os.MkdirAll(blobDir, 0o700); err != nil {
		return fmt.Errorf("create image dir: %w", err)
	}

	ref, err := name.ParseReference(image)
	if err != nil {
		return fmt.Errorf("parsing image ref: %w", err)
	}
	localImg, err := lookupImage(ref)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	if localImg != nil {
		return nil
	}

	img, err := remote.Image(ref, remote.WithPlatform(v1.Platform{OS: "linux", Architecture: "amd64"}))
	if err != nil {
		return fmt.Errorf("getting remote image: %w", err)
	}
	store, err := openStore()
	if err != nil {
		return fmt.Errorf("opening store: %w", err)
	}
	if err := store.WriteImage(img); err != nil {
		return fmt.Errorf("downloading image: %w", err)
	}

	paths, err := layerPaths(img)
	if err != nil {
		return err
	}
	for _, path := range paths {
		if err := installLayer(path); err != nil {
			return fmt.Errorf("installing layer %s: %w", filepath.Base(path), err)
		}
	}

	return addToIndex(store, img, ref)
}

func installLayer(archive string) error {
	base := filepath.Base(archive)
	hash, err := hashFile(archive)
	if err != nil {
		return err
	}
	if hash != base {
		if err := os.RemoveAll(archive); err != nil {
			return err
		}

		return fmt.Errorf("blob is corrupt (sha256 %s), removed it: pull again", hash)
	}

	dest := filepath.Join(rootDir, "layers", base)
	if _, err := os.Stat(dest); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	tmpRoot := filepath.Join(rootDir, "tmp")
	if err := os.MkdirAll(tmpRoot, 0o700); err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp(tmpRoot, "layer-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	staging := filepath.Join(tmpDir, "rootfs")
	if err := extract(archive, staging); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return err
	}

	return os.Rename(staging, dest)
}

func openStore() (layout.Path, error) {
	store, err := layout.FromPath(rootDir)
	if errors.Is(err, os.ErrNotExist) {
		return layout.Write(rootDir, empty.Index)
	}
	return store, err
}

func addToIndex(store layout.Path, img v1.Image, ref name.Reference) error {
	desc, err := partial.Descriptor(img)
	if err != nil {
		return fmt.Errorf("describing image: %w", err)
	}
	if desc.Annotations == nil {
		desc.Annotations = make(map[string]string)
	}
	desc.Annotations[refNameAnnotation] = ref.Name()
	return store.AppendDescriptor(*desc)
}

func layerPaths(img v1.Image) ([]string, error) {
	layers, err := img.Layers()
	if err != nil {
		return nil, fmt.Errorf("getting layers: %w", err)
	}

	var paths []string
	for _, layer := range layers {
		digest, err := layer.Digest()
		if err != nil {
			return nil, fmt.Errorf("getting layer digest: %w", err)
		}
		paths = append(paths, filepath.Join(blobDir, digest.Hex))
	}
	return paths, nil
}

func hashFile(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}
