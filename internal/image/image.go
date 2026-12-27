package image

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/match"
)

func Ensure(rootDir, name, url string) error {
	imageDir := filepath.Join(rootDir, "layers", name)
	if _, err := os.Stat(imageDir); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("checking image: %w", err)
	}

	tmpRoot := filepath.Join(rootDir, "tmp")
	if err := os.MkdirAll(tmpRoot, 0o700); err != nil {
		return fmt.Errorf("mkdir tmp: %w", err)
	}
	tmpDir, err := os.MkdirTemp(tmpRoot, ".image-*")
	if err != nil {
		return fmt.Errorf("creating tmp directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	archivePath := filepath.Join(tmpDir, fmt.Sprintf("%s.tar.gz", name))
	if err := download(url, archivePath); err != nil {
		return fmt.Errorf("downloading alpine image: %w", err)
	}

	stagingDir := filepath.Join(tmpDir, "image")
	if err := os.Mkdir(stagingDir, 0o700); err != nil {
		return fmt.Errorf("creating staging directory: %w", err)
	}
	if err := extract(archivePath, stagingDir); err != nil {
		return fmt.Errorf("extracting alpine image: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(imageDir), 0o700); err != nil {
		return err
	}
	if err := os.Rename(stagingDir, imageDir); err != nil {
		return fmt.Errorf("installing rootfs: %w", err)
	}

	return nil
}

func Lookup(image string) ([]string, error) {
	ref, err := name.ParseReference(image)
	if err != nil {
		return nil, fmt.Errorf("parsing image ref: %w", err)
	}
	store, err := layout.FromPath(rootDir)
	if err != nil {
		return nil, fmt.Errorf("opening store: %w", err)
	}

	index, err := store.ImageIndex()
	if err != nil {
		return nil, fmt.Errorf("reading index: %w", err)
	}
	manifest, err := index.IndexManifest()
	if err != nil {
		return nil, fmt.Errorf("parsing index: %w", err)
	}

	matches := match.Name(ref.Name())
	for _, desc := range manifest.Manifests {
		if matches(desc) {
			img, err := store.Image(desc.Digest)
			if err != nil {
				return nil, fmt.Errorf("getting image: %w", err)
			}
			layers, err := img.Layers()
			if err != nil {
				return nil, fmt.Errorf("getting image layers: %w", err)
			}
			var imageDigests []string
			for _, layer := range layers {
				digest, err := layer.Digest()
				if err != nil {
					return nil, fmt.Errorf("getting layer digest: %w", err)
				}
				imageDigests = append(imageDigests, digest.Hex)
			}
			return imageDigests, nil
		}
	}

	return nil, fmt.Errorf("image not found")
}
