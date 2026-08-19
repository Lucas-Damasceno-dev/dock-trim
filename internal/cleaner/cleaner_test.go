package cleaner

import (
	"context"
	"testing"
	"time"

	"github.com/Lucas-Damasceno-dev/dock-trim/internal/config"
	"github.com/Lucas-Damasceno-dev/dock-trim/internal/docker"
)

func TestShouldRemoveContainer(t *testing.T) {
	now := time.Now()
	cfg := config.ContainersConfig{
		Enabled:                true,
		RemoveStoppedOlderThan: 2 * time.Hour,
		RemoveExitedNonZero:    true,
		ExcludeNames:           []string{"db_*", "postgres"},
		ExcludeLabels:          []string{"preserve=true"},
	}

	// 1. Running container - never remove
	running := docker.ContainerSummary{
		ID:      "c1",
		Names:   []string{"/web-app"},
		State:   "running",
		Created: now.Add(-10 * time.Hour),
	}
	shouldRemove, _ := ShouldRemoveContainer(running, cfg, now)
	if shouldRemove {
		t.Errorf("running container should not be removed")
	}

	// 2. Stopped container older than 2h - remove
	stoppedOld := docker.ContainerSummary{
		ID:      "c2",
		Names:   []string{"/old-worker"},
		State:   "exited",
		Created: now.Add(-3 * time.Hour),
	}
	shouldRemove, _ = ShouldRemoveContainer(stoppedOld, cfg, now)
	if !shouldRemove {
		t.Errorf("stopped old container should be removed")
	}

	// 3. Excluded by name
	excludedByName := docker.ContainerSummary{
		ID:      "c3",
		Names:   []string{"/db_postgres"},
		State:   "exited",
		Created: now.Add(-10 * time.Hour),
	}
	shouldRemove, _ = ShouldRemoveContainer(excludedByName, cfg, now)
	if shouldRemove {
		t.Errorf("container matching db_* should be preserved")
	}

	// 4. Excluded by label
	excludedByLabel := docker.ContainerSummary{
		ID:      "c4",
		Names:   []string{"/worker"},
		State:   "exited",
		Created: now.Add(-10 * time.Hour),
		Labels:  map[string]string{"preserve": "true"},
	}
	shouldRemove, _ = ShouldRemoveContainer(excludedByLabel, cfg, now)
	if shouldRemove {
		t.Errorf("container with preserve=true label should be preserved")
	}
}

func TestShouldRemoveImage(t *testing.T) {
	now := time.Now()
	cfg := config.ImagesConfig{
		Enabled:                 true,
		RemoveDangling:          true,
		RemoveUntaggedOlderThan: 24 * time.Hour,
		ExcludePatterns:         []string{"base-*", "production:*"},
	}

	// 1. Image in use - never remove
	inUse := docker.ImageSummary{
		ID:       "img1",
		RepoTags: []string{"test:v1"},
		InUse:    true,
		Created:  now.Add(-100 * time.Hour),
	}
	shouldRemove, _ := ShouldRemoveImage(inUse, cfg, now)
	if shouldRemove {
		t.Errorf("image in use should not be removed")
	}

	// 2. Dangling image
	dangling := docker.ImageSummary{
		ID:       "img2",
		RepoTags: []string{"<none>:<none>"},
		Dangling: true,
		InUse:    false,
		Created:  now.Add(-1 * time.Hour),
	}
	shouldRemove, _ = ShouldRemoveImage(dangling, cfg, now)
	if !shouldRemove {
		t.Errorf("dangling image should be removed")
	}

	// 3. Excluded by pattern
	excluded := docker.ImageSummary{
		ID:       "img3",
		RepoTags: []string{"base-ubuntu:latest"},
		InUse:    false,
		Created:  now.Add(-100 * time.Hour),
	}
	shouldRemove, _ = ShouldRemoveImage(excluded, cfg, now)
	if shouldRemove {
		t.Errorf("base-* image should be preserved")
	}
}

// MockDockerClient implements docker.DockerClient for deterministic testing
type MockDockerClient struct {
	containers []docker.ContainerSummary
	images     []docker.ImageSummary
	volumes    []docker.VolumeSummary
	cacheSize  int64

	removedContainers []string
	removedImages     []string
	removedVolumes    []string
}

func (m *MockDockerClient) Ping(ctx context.Context) error { return nil }
func (m *MockDockerClient) ListContainers(ctx context.Context) ([]docker.ContainerSummary, error) {
	return m.containers, nil
}
func (m *MockDockerClient) RemoveContainer(ctx context.Context, id string, force bool) error {
	m.removedContainers = append(m.removedContainers, id)
	return nil
}
func (m *MockDockerClient) ListImages(ctx context.Context) ([]docker.ImageSummary, error) {
	return m.images, nil
}
func (m *MockDockerClient) RemoveImage(ctx context.Context, id string, force bool) error {
	m.removedImages = append(m.removedImages, id)
	return nil
}
func (m *MockDockerClient) ListVolumes(ctx context.Context) ([]docker.VolumeSummary, error) {
	return m.volumes, nil
}
func (m *MockDockerClient) RemoveVolume(ctx context.Context, name string, force bool) error {
	m.removedVolumes = append(m.removedVolumes, name)
	return nil
}
func (m *MockDockerClient) ListBuildCache(ctx context.Context) ([]docker.BuildCacheSummary, error) {
	return []docker.BuildCacheSummary{{ID: "cache1", Size: m.cacheSize}}, nil
}
func (m *MockDockerClient) PruneBuildCache(ctx context.Context, keepDuration time.Duration, pruneAll bool) (int64, error) {
	return m.cacheSize, nil
}

func TestEngine_DryRunVsExecution(t *testing.T) {
	now := time.Now()
	mock := &MockDockerClient{
		containers: []docker.ContainerSummary{
			{
				ID:      "c11111111111",
				Names:   []string{"/test-container"},
				State:   "exited",
				Created: now.Add(-50 * time.Hour),
				SizeRw:  1024 * 1024 * 50, // 50 MB
			},
		},
		images: []docker.ImageSummary{
			{
				ID:       "img111111111",
				RepoTags: []string{"<none>:<none>"},
				Dangling: true,
				Size:     1024 * 1024 * 150, // 150 MB
			},
		},
		volumes: []docker.VolumeSummary{
			{
				Name:      "64char_anon_vol_000000000000000000000000000000000000000000000000",
				Anonymous: true,
				InUse:     false,
				Size:      1024 * 1024 * 100, // 100 MB
			},
		},
		cacheSize: 1024 * 1024 * 500, // 500 MB
	}

	cfg := config.DefaultConfig()
	engine := NewEngine(mock, cfg)

	// 1. Test Dry Run
	dryReport, err := engine.Run(context.Background(), true)
	if err != nil {
		t.Fatalf("dry run failed: %v", err)
	}

	if !dryReport.DryRun {
		t.Errorf("expected report.DryRun = true")
	}
	if len(mock.removedContainers) != 0 || len(mock.removedImages) != 0 || len(mock.removedVolumes) != 0 {
		t.Errorf("dry-run should not call removal methods on mock client")
	}
	if dryReport.TotalBytesReclaimed == 0 {
		t.Errorf("expected dry-run to estimate reclaimed bytes")
	}

	// 2. Test Execution Mode
	execReport, err := engine.Run(context.Background(), false)
	if err != nil {
		t.Fatalf("exec run failed: %v", err)
	}

	if execReport.DryRun {
		t.Errorf("expected report.DryRun = false")
	}
	if len(mock.removedContainers) != 1 || mock.removedContainers[0] != "c11111111111" {
		t.Errorf("expected c11111111111 to be removed")
	}
	if len(mock.removedImages) != 1 || mock.removedImages[0] != "img111111111" {
		t.Errorf("expected img111111111 to be removed")
	}

	// Check text output rendering
	renderedText := execReport.RenderText()
	if len(renderedText) == 0 {
		t.Errorf("rendered text report should not be empty")
	}
}
