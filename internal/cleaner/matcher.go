package cleaner

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Lucas-Damasceno-dev/dock-trim/internal/config"
	"github.com/Lucas-Damasceno-dev/dock-trim/internal/docker"
)

func globToRegex(pattern string) (*regexp.Regexp, error) {
	var sb strings.Builder
	sb.WriteString("(?i)^")
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch c {
		case '*':
			sb.WriteString(".*")
		case '?':
			sb.WriteString(".")
		case '.', '+', '(', ')', '|', '^', '$', '[', ']', '{', '}', '\\':
			sb.WriteByte('\\')
			sb.WriteByte(c)
		default:
			sb.WriteByte(c)
		}
	}
	sb.WriteString("$")
	return regexp.Compile(sb.String())
}

// MatchPattern checks if string matches a glob pattern (with / support) or prefix/exact
func MatchPattern(pattern, value string) bool {
	pattern = strings.TrimSpace(pattern)
	value = strings.TrimSpace(value)
	if pattern == "" || value == "" {
		return false
	}

	matchSingle := func(pat, val string) bool {
		if strings.EqualFold(pat, val) {
			return true
		}
		if re, err := globToRegex(pat); err == nil && re.MatchString(val) {
			return true
		}
		if !strings.ContainsAny(pat, "*?") && strings.Contains(strings.ToLower(val), strings.ToLower(pat)) {
			return true
		}
		return false
	}

	// 1. Match against full value
	if matchSingle(pattern, value) {
		return true
	}

	// 2. Basename match if value contains / (e.g. pattern "base-*" matching "myorg/base-alpine:3.18")
	if lastSlash := strings.LastIndex(value, "/"); lastSlash != -1 {
		if matchSingle(pattern, value[lastSlash+1:]) {
			return true
		}
	}

	return false
}

// ShouldRemoveContainer determines if a container matches pruning criteria
func ShouldRemoveContainer(c docker.ContainerSummary, cfg config.ContainersConfig, now time.Time) (bool, string) {
	if !cfg.Enabled {
		return false, "container pruning disabled"
	}

	// Never remove active containers or containers in transition
	if c.State == "running" || c.State == "paused" || c.State == "restarting" || c.State == "removing" {
		return false, fmt.Sprintf("container is active or in transition (%s)", c.State)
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

// RepositoryName extracts repository name from a repo tag (e.g., "org/app:v1" -> "org/app")
func RepositoryName(repoTag string) string {
	lastSlash := strings.LastIndex(repoTag, "/")
	if lastSlash == -1 {
		parts := strings.Split(repoTag, ":")
		return parts[0]
	}
	sub := repoTag[lastSlash:]
	colon := strings.Index(sub, ":")
	if colon != -1 {
		return repoTag[:lastSlash+colon]
	}
	return repoTag
}

// ComputeKeepLatestImageIDs identifies image IDs that belong to the latest N images per repository
func ComputeKeepLatestImageIDs(images []docker.ImageSummary, keepN int) map[string]bool {
	if keepN <= 0 {
		return make(map[string]bool)
	}

	repoImages := make(map[string][]docker.ImageSummary)
	for _, img := range images {
		if img.Dangling {
			continue
		}
		seenRepos := make(map[string]bool)
		for _, tag := range img.RepoTags {
			if tag == "" || tag == "<none>:<none>" {
				continue
			}
			repo := RepositoryName(tag)
			if !seenRepos[repo] {
				seenRepos[repo] = true
				repoImages[repo] = append(repoImages[repo], img)
			}
		}
	}

	keepIDs := make(map[string]bool)
	for _, imgList := range repoImages {
		sort.SliceStable(imgList, func(i, j int) bool {
			return imgList[i].Created.After(imgList[j].Created)
		})
		limit := keepN
		if limit > len(imgList) {
			limit = len(imgList)
		}
		for i := 0; i < limit; i++ {
			keepIDs[imgList[i].ID] = true
		}
	}
	return keepIDs
}

// ShouldRemoveImage determines if an image matches pruning criteria
func ShouldRemoveImage(img docker.ImageSummary, cfg config.ImagesConfig, now time.Time) (bool, string) {
	return ShouldRemoveImageWithKeepList(img, cfg, now, nil)
}

// ShouldRemoveImageWithKeepList determines if an image matches pruning criteria taking keep_latest_n into account
func ShouldRemoveImageWithKeepList(img docker.ImageSummary, cfg config.ImagesConfig, now time.Time, keepLatestIDs map[string]bool) (bool, string) {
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

	// Untagged/dangling older than retention threshold
	if img.Dangling && cfg.RemoveUntaggedOlderThan > 0 {
		age := now.Sub(img.Created)
		if age >= cfg.RemoveUntaggedOlderThan {
			return true, "untagged dangling image past retention threshold"
		}
	}

	// Active KeepLatestN rule for tagged images
	if !img.Dangling && cfg.KeepLatestN > 0 && keepLatestIDs != nil {
		if keepLatestIDs[img.ID] {
			return false, fmt.Sprintf("preserved as one of latest %d images", cfg.KeepLatestN)
		}
		return true, fmt.Sprintf("exceeds keep_latest_n retention (%d) for repository", cfg.KeepLatestN)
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
