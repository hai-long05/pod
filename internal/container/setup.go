package container

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/hai-long05/pod/internal/image"
)

func setup(containerID string) error {
	if err := createContainerDirs(containerID); err != nil {
		return err
	}
	if err := setupImage(); err != nil {
		return err
	}

	return nil
}

func createContainerDirs(containerID string) error {
	containerPath := filepath.Join(PodRootDir, "containers", containerID)

	if err := os.MkdirAll(containerPath, 0o700); err != nil {
		return fmt.Errorf("creating container directory: %w", err)
	}
	cDirs := []string{"upper", "work", "merged"}
	for _, d := range cDirs {
		cDirPath := filepath.Join(containerPath, d)
		if err := os.Mkdir(cDirPath, 0o700); err != nil {
			return fmt.Errorf("creating container directory: %w", err)
		}
	}
	if err := os.Chmod(filepath.Join(containerPath, "upper"), 0o755); err != nil {
		return fmt.Errorf("chmod upper: %w", err)
	}

	return nil
}

func setupImage() error {
	tmpPath := filepath.Join(PodRootDir, "tmp")
	if err := os.MkdirAll(tmpPath, 0o700); err != nil {
		return fmt.Errorf("mkdir tmp: %w", err)
	}
	tmpDir, err := os.MkdirTemp(tmpPath, ".image-*")
	if err != nil {
		return fmt.Errorf("creating tmp directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	imagePath := filepath.Join(tmpDir, "alpine.tar.gz")
	if err := image.Download(alpineURL, imagePath); err != nil {
		return fmt.Errorf("downloading alpine image: %w", err)
	}

	stagingDir := filepath.Join(tmpDir, "image")
	if err := os.Mkdir(stagingDir, 0o700); err != nil {
		return fmt.Errorf("creating staging directory: %w", err)
	}
	if err := image.Extract(imagePath, stagingDir); err != nil {
		return fmt.Errorf("extracting alpine image: %w", err)
	}

	imageDir := filepath.Join(PodRootDir, "layers", "alpine")
	if _, err := os.Stat(imageDir); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("checking image: %w", err)
	}
	if err := os.Mkdir(filepath.Dir(imageDir), 0o700); err != nil {
		return err
	}
	if err := os.Rename(stagingDir, imageDir); err != nil {
		return fmt.Errorf("installing rootfs: %w", err)
	}

	return nil
}
