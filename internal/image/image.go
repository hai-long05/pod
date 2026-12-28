package image

import (
	"fmt"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/match"
)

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
