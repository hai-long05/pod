package container

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
)

type CgroupConfigs struct {
	Memory    string
	CPUS      float64
	PidLimits string
}

func prepare(containerID string, cgroupCfg CgroupConfigs) error {
	if err := createCgroupDirs(containerID, cgroupCfg); err != nil {
		return err
	}

	return createOverlayDirs(containerID)
}

func createOverlayDirs(containerID string) error {
	containerDir := filepath.Join(rootDir, "containers", containerID)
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

func createCgroupDirs(containerID string, cgroupCfg CgroupConfigs) error {
	cgroupContainerDir := filepath.Join(cgroupDir, containerID)
	if err := os.MkdirAll(cgroupContainerDir, 0o700); err != nil {
		return fmt.Errorf("creating cgroup directory: %w", err)
	}

	if _, err := os.Create(filepath.Join(cgroupContainerDir, "memory.max")); err != nil {
		return fmt.Errorf("creating cgroup memory file: %w", err)
	}
	if _, err := os.Create(filepath.Join(cgroupContainerDir, "memory.swap.max")); err != nil {
		return fmt.Errorf("creating cgroup memory file: %w", err)
	}
	if _, err := os.Create(filepath.Join(cgroupContainerDir, "cpu.max")); err != nil {
		return fmt.Errorf("creating cgroup cpu file: %w", err)
	}
	if _, err := os.Create(filepath.Join(cgroupContainerDir, "pids.max")); err != nil {
		return fmt.Errorf("creating cgroup cpu file: %w", err)
	}

	cpusQuota := strconv.FormatInt(int64(math.Round(cgroupCfg.CPUS*100000)), 10)
	limits := []struct{ file, value string }{
		{"memory.max", cgroupCfg.Memory},
		{"memory.swap.max", "0"},
		{"cpu.max", cpusQuota + " 100000"},
		{"pids.max", cgroupCfg.PidLimits},
	}
	for _, l := range limits {
		if err := os.WriteFile(filepath.Join(cgroupContainerDir, l.file), []byte(l.value), 0o644); err != nil {
			return fmt.Errorf("setting %s to %q: %w", l.file, l.value, err)
		}
	}

	return nil
}
