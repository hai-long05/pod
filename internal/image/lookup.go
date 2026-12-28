package image

import (
	"errors"
	"fmt"
	"os"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/match"
)

var ErrNotFound = errors.New("image not found")

type Image struct {
	Layers []string
	Config v1.Config
}

func Lookup(image string) (*Image, error) {
	ref, err := name.ParseReference(image)
	if err != nil {
		return nil, fmt.Errorf("parsing image ref: %w", err)
	}
	img, err := lookupImage(ref)
	if err != nil {
		return nil, fmt.Errorf("lookup image: %w", err)
	}

	layers, err := img.Layers()
	if err != nil {
		return nil, fmt.Errorf("getting image layers: %w", err)
	}
	var imgLayers []string
	for _, layer := range layers {
		digest, err := layer.Digest()
		if err != nil {
			return nil, fmt.Errorf("getting layer digest: %w", err)
		}
		imgLayers = append(imgLayers, digest.Hex)
	}

	config, err := img.ConfigFile()
	if err != nil {
		return nil, fmt.Errorf("getting config file: %w", err)
	}

	return &Image{
		Layers: imgLayers,
		Config: config.Config,
	}, nil
}

func lookupImage(ref name.Reference) (v1.Image, error) {
	store, err := layout.FromPath(rootDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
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
	return nil, ErrNotFound
}
