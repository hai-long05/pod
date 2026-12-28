package image

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/match"
)

const refNameAnnotation = "org.opencontainers.image.ref.name"

func ListImages() ([]string, error) {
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

	var names []string
	for _, desc := range manifest.Manifests {
		name, ok := desc.Annotations[refNameAnnotation]
		if !ok {
			continue
		}
		names = append(names, name)
	}

	return names, nil
}

func RemoveImage(image string) error {
	ref, err := name.ParseReference(image)
	if err != nil {
		return fmt.Errorf("parsing image ref: %w", err)
	}
	if _, err := lookupImage(ref); err != nil {
		return err
	}

	store, err := layout.FromPath(rootDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("opening store: %w", err)
	}
	if err := store.RemoveDescriptors(match.Name(ref.Name())); err != nil {
		return fmt.Errorf("removing descriptor: %w", err)
	}

	if err := removeUnused(store); err != nil {
		return fmt.Errorf("remove unused layers: %w", err)
	}

	return nil
}

func usedDigests(store layout.Path) (map[v1.Hash]bool, error) {
	index, err := store.ImageIndex()
	if err != nil {
		return nil, fmt.Errorf("reading index: %w", err)
	}
	indexManifest, err := index.IndexManifest()
	if err != nil {
		return nil, fmt.Errorf("parsing index: %w", err)
	}

	used := make(map[v1.Hash]bool)
	for _, desc := range indexManifest.Manifests {
		img, err := store.Image(desc.Digest)
		if err != nil {
			return nil, fmt.Errorf("getting image %s: %w", desc.Digest, err)
		}
		manifest, err := img.Manifest()
		if err != nil {
			return nil, fmt.Errorf("reading manifest %s: %w", desc.Digest, err)
		}

		used[desc.Digest] = true
		used[manifest.Config.Digest] = true
		for _, layer := range manifest.Layers {
			used[layer.Digest] = true
		}
	}
	return used, nil
}

func removeUnused(store layout.Path) error {
	used, err := usedDigests(store)
	if err != nil {
		return err
	}
	blobs, err := os.ReadDir(blobDir)
	if err != nil {
		return err
	}
	for _, blob := range blobs {
		digest := v1.Hash{Algorithm: "sha256", Hex: blob.Name()}
		if used[digest] {
			continue
		}
		if err := os.RemoveAll(filepath.Join(rootDir, "layers", digest.Hex)); err != nil {
			return err
		}
		if err := store.RemoveBlob(digest); err != nil {
			return err
		}
	}
	return nil
}
