package image

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/match"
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
	if err != nil {
		return err
	}
	if localImg != nil {
		return nil
	}

	img, err := remote.Image(ref, remote.WithPlatform(v1.Platform{OS: "linux", Architecture: "amd64"}))
	if err != nil {
		return fmt.Errorf("getting remote image: %w", err)
	}
	if err := saveToStore(img, ref); err != nil {
		return err
	}

	paths, err := layerPaths(img)
	if err != nil {
		return err
	}
	for _, path := range paths {
		dest := filepath.Join(rootDir, "layers", filepath.Base(path))
		if err := extract(path, dest); err != nil {
			return fmt.Errorf("extracting %s archive: %w", path, err)
		}
	}

	return nil
}

func lookupImage(ref name.Reference) (v1.Image, error) {
	store, err := layout.FromPath(rootDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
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
			return store.Image(desc.Digest)
		}
	}
	return nil, nil
}

func saveToStore(img v1.Image, image name.Reference) error {
	store, err := layout.FromPath(rootDir)
	if err != nil {
		store, err = layout.Write(rootDir, empty.Index)
		if err != nil {
			return err
		}
	}
	return store.ReplaceImage(img, match.Name(image.Name()),
		layout.WithAnnotations(map[string]string{
			"org.opencontainers.image.ref.name": image.Name(),
		}))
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
