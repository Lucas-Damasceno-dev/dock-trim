package cleaner

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/Lucas-Damasceno-dev/dock-trim/internal/config"
	"github.com/Lucas-Damasceno-dev/dock-trim/internal/docker"
)

// MatchPattern checks if string matches a glob pattern or prefix/exact
func MatchPattern(pattern, value string) bool {
	pattern = strings.TrimSpace(pattern)
	value = strings.TrimSpace(value)
	if pattern == "" || value == "" {
		return false
	}
	matched, err := filepath.Match(pattern, value)
	if err == nil && matched {
		return true
	}
	// Case insensitive substring or wildcard check
	if strings.Contains(strings.ToLower(value), strings.ToLower(pattern)) {
		return true
	}
	return false
}

// ShouldRemoveContainer determines if a container matches pruning criteria
func ShouldRemoveContainer(c docker.ContainerSummary, cfg config.ContainersConfig, now time.Time) (bool, string) {
	if !cfg.Enabled {
		return false, "container pruning disabled"
	}

	// Never remove running or paused containers
	if c.State == "running" || c.State == "paused" {
		return false, "container is currently running or paused"
	}

	// Check excluded labels
	for _, exclLabel := range cfg.ExcludeLabels {
		parts := strings.SplitN(exclLabel, "=", 2)
		if len(parts) == 2 {
			if c.Labels[parts[0]] == parts[1] {
				return false, "excluded by label " + exclLabel
			}
		} else if _, ok := c.Labels[exclLabel]; ok {
			return false, "excluded by label key " + exclLabel
		}
	}

	// Check excluded names
	for _, name := range c.Names {
		cleanName := strings.TrimPrefix(name, "/")
		for _, exclPattern := range cfg.ExcludeNames {
			if MatchPattern(exclPattern, cleanName) {
				return false, "excluded by name pattern " + exclPattern
			}
		}
	}

	// Check exit status
	if cfg.RemoveExitedNonZero && c.ExitCode != 0 {
		return true, "exited with non-zero status"
	}

	// Check age
	if cfg.RemoveStoppedOlderThan > 0 {
		age := now.Sub(c.Created)
		if age >= cfg.RemoveStoppedOlderThan {
			return true, "stopped for longer than retention threshold"
		}
		return false, "container within retention window"
	}

	return true, "stopped container marked for removal"
}

// ShouldRemoveImage determines if an image matches pruning criteria
func ShouldRemoveImage(img docker.ImageSummary, cfg config.ImagesConfig, now time.Time) (bool, string) {
	if !cfg.Enabled {
		return false, "image pruning disabled"
	}

	if img.InUse {
		return false, "image in use by active/stopped container"
	}

	// Dangling image
	if img.Dangling && cfg.RemoveDangling {
		return true, "dangling image (<none>:<none>)"
	}

	// Check excluded repo/tag patterns
	for _, tag := range img.RepoTags {
		for _, pattern := range cfg.ExcludePatterns {
			if MatchPattern(pattern, tag) {
				return false, "excluded by pattern " + pattern
			}
		}
	}

	// Untagged or aged
	if cfg.RemoveUntaggedOlderThan > 0 {
		age := now.Sub(img.Created)
		if age >= cfg.RemoveUntaggedOlderThan {
			return true, "untagged/aged image past retention threshold"
		}
	}

	return false, "image protected or not eligible"
}

// ShouldRemoveVolume determines if a volume matches pruning criteria
func ShouldRemoveVolume(v docker.VolumeSummary, cfg config.VolumesConfig, now time.Time) (bool, string) {
	if !cfg.Enabled {
		return false, "volume pruning disabled"
	}

	if v.InUse {
		return false, "volume in use by container"
	}

	// Check excluded names
	for _, pattern := range cfg.ExcludeNames {
		if MatchPattern(pattern, v.Name) {
			return false, "excluded by volume name pattern " + pattern
		}
	}

	// Anonymous volume filter
	if cfg.RemoveAnonymousOnly && !v.Anonymous {
		return false, "named volume preserved (remove_anonymous_only is enabled)"
	}

	if cfg.RemoveUnusedOlderThan > 0 && !v.CreatedAt.IsZero() {
		if now.Sub(v.CreatedAt) < cfg.RemoveUnusedOlderThan {
			return false, "volume within retention window"
		}
	}

	return true, "unused volume marked for removal"
}
