package container

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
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

	if cgroupCfg.CPUS < 0 {
		return fmt.Errorf("invalid cpus %v: must not be negative", cgroupCfg.CPUS)
	}

	var cpuMax, swapMax string
	if cgroupCfg.CPUS > 0 {
		cpuMax = fmt.Sprintf("%d 100000", int64(math.Round(cgroupCfg.CPUS*100000)))
	}
	if cgroupCfg.Memory != "" {
		swapMax = "0"
	}

	limits := []struct{ file, value string }{
		{"memory.max", cgroupCfg.Memory},
		{"memory.swap.max", swapMax},
		{"cpu.max", cpuMax},
		{"pids.max", cgroupCfg.PidLimits},
	}
	for _, l := range limits {
		if l.value == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(cgroupContainerDir, l.file), []byte(l.value), 0o644); err != nil {
			return fmt.Errorf("setting %s to %q: %w", l.file, l.value, err)
		}
	}

	return nil
}
