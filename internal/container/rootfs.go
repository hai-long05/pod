package container

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/hai-long05/pod/internal/image"
)

func prepare(containerID string) error {
	if err := createOverlayDirs(containerID); err != nil {
		return err
	}
	return image.Ensure(RootDir, "alpine", alpineURL)
}

func createOverlayDirs(containerID string) error {
	containerDir := filepath.Join(RootDir, "containers", containerID)
	if err := os.MkdirAll(containerDir, 0o700); err != nil {
		return fmt.Errorf("creating container directory: %w", err)
	}

	for _, name := range []string{"upper", "work", "merged"} {
		dir := filepath.Join(containerDir, name)
		if err := os.Mkdir(dir, 0o700); err != nil {
			return fmt.Errorf("creating %s directory: %w", name, err)
		}
	}
	if err := os.Chmod(filepath.Join(containerDir, "upper"), 0o755); err != nil {
		return fmt.Errorf("chmod upper: %w", err)
	}

	return nil
}
