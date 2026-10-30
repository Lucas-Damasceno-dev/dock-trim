package cleaner

import (
	"context"
	"fmt"
	"sync"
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
func (m *MockDockerClient) Close() error { return nil }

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

func TestVULN03_ProtectRestartingAndRemovingContainers(t *testing.T) {
	now := time.Now()
	cfg := config.ContainersConfig{
		Enabled:                true,
		RemoveStoppedOlderThan: 1 * time.Hour,
		RemoveExitedNonZero:    true,
	}

	states := []string{"restarting", "removing", "running", "paused"}
	for _, state := range states {
		c := docker.ContainerSummary{
			ID:       "cnt-" + state,
			Names:    []string{"/active-" + state},
			State:    state,
			Created:  now.Add(-24 * time.Hour),
			ExitCode: 137,
		}
		shouldRemove, reason := ShouldRemoveContainer(c, cfg, now)
		if shouldRemove {
			t.Errorf("expected container in %s state to be protected, but got shouldRemove=true: %s", state, reason)
		}
	}
}

func TestVULN04_TaggedImagesNotRemovedByUntaggedRetention(t *testing.T) {
	now := time.Now()
	cfg := config.ImagesConfig{
		Enabled:                 true,
		RemoveDangling:          false,
		RemoveUntaggedOlderThan: 24 * time.Hour,
		KeepLatestN:             0,
	}

	taggedOld := docker.ImageSummary{
		ID:       "sha256:1111222233334444",
		RepoTags: []string{"myorg/production-app:v1.0.0"},
		Dangling: false,
		InUse:    false,
		Created:  now.Add(-100 * time.Hour),
	}

	shouldRemove, reason := ShouldRemoveImage(taggedOld, cfg, now)
	if shouldRemove {
		t.Errorf("tagged image must not be removed by RemoveUntaggedOlderThan, got removed with reason: %s", reason)
	}

	// Dangling old should be removed
	danglingOld := docker.ImageSummary{
		ID:       "sha256:9999888877776666",
		RepoTags: []string{"<none>:<none>"},
		Dangling: true,
		InUse:    false,
		Created:  now.Add(-100 * time.Hour),
	}
	shouldRemove, _ = ShouldRemoveImage(danglingOld, cfg, now)
	if !shouldRemove {
		t.Errorf("dangling image older than retention threshold must be removed")
	}
}

func TestVULN04_KeepLatestN(t *testing.T) {
	now := time.Now()
	cfg := config.ImagesConfig{
		Enabled:     true,
		KeepLatestN: 2,
	}

	images := []docker.ImageSummary{
		{
			ID:       "img-v3",
			RepoTags: []string{"myorg/app:v3"},
			Created:  now.Add(-1 * time.Hour),
		},
		{
			ID:       "img-v2",
			RepoTags: []string{"myorg/app:v2"},
			Created:  now.Add(-2 * time.Hour),
		},
		{
			ID:       "img-v1",
			RepoTags: []string{"myorg/app:v1"},
			Created:  now.Add(-3 * time.Hour),
		},
		{
			ID:       "img-v0",
			RepoTags: []string{"myorg/app:v0"},
			Created:  now.Add(-4 * time.Hour),
		},
	}

	keepIDs := ComputeKeepLatestImageIDs(images, cfg.KeepLatestN)
	if !keepIDs["img-v3"] || !keepIDs["img-v2"] {
		t.Errorf("expected latest 2 images to be kept: v3 and v2")
	}
	if keepIDs["img-v1"] || keepIDs["img-v0"] {
		t.Errorf("expected older images v1 and v0 not to be in keep list")
	}

	// Test decision with ShouldRemoveImageWithKeepList
	rmV3, _ := ShouldRemoveImageWithKeepList(images[0], cfg, now, keepIDs)
	if rmV3 {
		t.Errorf("img-v3 should be kept by KeepLatestN")
	}
	rmV1, reasonV1 := ShouldRemoveImageWithKeepList(images[2], cfg, now, keepIDs)
	if !rmV1 {
		t.Errorf("img-v1 should be removed by KeepLatestN, reason: %s", reasonV1)
	}
}

func TestVULN07_SafeShortID_NoPanicOnShortOrSha256(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"", ""},
		{"a", "a"},
		{"c1", "c1"},
		{"123456789012", "123456789012"},
		{"123456789012345", "123456789012"},
		{"sha256:719876543210abcd", "719876543210"},
		{"sha256:short", "short"},
	}

	for _, c := range cases {
		actual := SafeShortID(c.input)
		if actual != c.expected {
			t.Errorf("SafeShortID(%q) = %q, expected %q", c.input, actual, c.expected)
		}
	}

	// Ensure Engine.Run does not panic on very short IDs
	mock := &MockDockerClient{
		containers: []docker.ContainerSummary{
			{
				ID:      "c",
				State:   "exited",
				Created: time.Now().Add(-50 * time.Hour),
			},
		},
		images: []docker.ImageSummary{
			{
				ID:       "i",
				Dangling: true,
				Created:  time.Now().Add(-50 * time.Hour),
			},
		},
	}
	cfg := config.DefaultConfig()
	engine := NewEngine(mock, cfg)
	report, err := engine.Run(context.Background(), true)
	if err != nil {
		t.Fatalf("engine run failed on short IDs: %v", err)
	}
	if len(report.Items) < 2 {
		t.Errorf("expected at least 2 items processed without panic, got %d", len(report.Items))
	}
}

func TestVULN08_MatchPattern_RepositoryNamespaces(t *testing.T) {
	cases := []struct {
		pattern string
		value   string
		matched bool
	}{
		{"org/*", "org/myapp:latest", true},
		{"*/service:*", "ghcr.io/myteam/service:v1.2", true},
		{"base-*", "base-alpine:3.18", true},
		{"base-*", "myorg/base-alpine:3.18", true},
		{"production*", "production:latest", true},
		{"production*", "myorg/production-api:1.0", true},
		{"postgres", "postgres", true},
		{"postgres", "db_postgres", true},
		{"redis", "memcached", false},
	}

	for _, c := range cases {
		result := MatchPattern(c.pattern, c.value)
		if result != c.matched {
			t.Errorf("MatchPattern(%q, %q) = %v, expected %v", c.pattern, c.value, result, c.matched)
		}
	}
}

func TestVULN09_Report_ConcurrencyRace(t *testing.T) {
	report := &Report{
		StartTime: time.Now(),
		DryRun:    false,
	}

	var wg sync.WaitGroup
	workers := 100

	for i := 0; i < workers; i++ {
		wg.Add(2)
		go func(idx int) {
			defer wg.Done()
			report.AddItem(RemovedItem{
				Type:   ActionContainer,
				ID:     SafeShortID(fmt.Sprintf("container-%d", idx)),
				Name:   fmt.Sprintf("worker-%d", idx),
				Size:   1024,
				Reason: "test concurrent add",
			})
		}(i)

		go func(idx int) {
			defer wg.Done()
			report.AddError(fmt.Sprintf("error-%d", idx))
		}(i)
	}

	wg.Wait()

	if len(report.Items) != workers {
		t.Errorf("expected %d items, got %d", workers, len(report.Items))
	}
	if len(report.Errors) != workers {
		t.Errorf("expected %d errors, got %d", workers, len(report.Errors))
	}

	// Ensure RenderText and RenderJSON are safe to call
	_ = report.RenderText()
	jsonOut, err := report.RenderJSON()
	if err != nil || len(jsonOut) == 0 {
		t.Errorf("expected RenderJSON to succeed, got %v", err)
	}
}
