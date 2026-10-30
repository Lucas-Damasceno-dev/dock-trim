package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if !cfg.Containers.Enabled {
		t.Errorf("expected containers to be enabled by default")
	}
	if cfg.Containers.RemoveStoppedOlderThan != 24*time.Hour {
		t.Errorf("expected 24h retention, got %v", cfg.Containers.RemoveStoppedOlderThan)
	}
	if cfg.Interval != 6*time.Hour {
		t.Errorf("expected 6h interval, got %v", cfg.Interval)
	}
}

func TestLoadConfig_NonExistent(t *testing.T) {
	cfg, err := LoadConfig("non-existent-file.yaml")
	if err != nil {
		t.Fatalf("unexpected error for non-existent file: %v", err)
	}
	if cfg == nil {
		t.Fatal("expected default config, got nil")
	}
}

func TestSaveAndLoadConfig(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "dock-trim.yaml")

	if err := SaveDefaultConfig(configPath); err != nil {
		t.Fatalf("failed to save default config: %v", err)
	}

	loaded, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("failed to load saved config: %v", err)
	}

	if loaded.Images.KeepLatestN != 3 {
		t.Errorf("mismatch in loaded config images keep latest N: got %d", loaded.Images.KeepLatestN)
	}
}

func TestLoadConfig_CustomYaml(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "custom.yaml")

	yamlContent := `
interval: 2h
dry_run: true
containers:
  enabled: true
  remove_stopped_older_than: 12h
  exclude_names:
    - "my-important-container"
images:
  enabled: false
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("failed to write custom config: %v", err)
	}

	loaded, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("failed to load custom config: %v", err)
	}

	if loaded.Interval != 2*time.Hour {
		t.Errorf("expected 2h interval, got %v", loaded.Interval)
	}
	if !loaded.DryRun {
		t.Errorf("expected dry_run = true")
	}
	if loaded.Images.Enabled {
		t.Errorf("expected images.enabled = false")
	}
	if len(loaded.Containers.ExcludeNames) != 1 || loaded.Containers.ExcludeNames[0] != "my-important-container" {
		t.Errorf("unexpected exclude names: %v", loaded.Containers.ExcludeNames)
	}
}

func TestVULN10_ConfigValidation(t *testing.T) {
	// Base valid config
	base := DefaultConfig()
	if err := base.Validate(); err != nil {
		t.Fatalf("default config should be valid: %v", err)
	}

	// Negative interval
	c1 := DefaultConfig()
	c1.Interval = -1 * time.Hour
	if err := c1.Validate(); err == nil {
		t.Errorf("expected error for negative interval")
	}

	// Zero interval
	c2 := DefaultConfig()
	c2.Interval = 0
	if err := c2.Validate(); err == nil {
		t.Errorf("expected error for zero interval")
	}

	// Negative remove_stopped_older_than
	c3 := DefaultConfig()
	c3.Containers.RemoveStoppedOlderThan = -5 * time.Minute
	if err := c3.Validate(); err == nil {
		t.Errorf("expected error for negative remove_stopped_older_than")
	}

	// Negative remove_untagged_older_than
	c4 := DefaultConfig()
	c4.Images.RemoveUntaggedOlderThan = -10 * time.Minute
	if err := c4.Validate(); err == nil {
		t.Errorf("expected error for negative remove_untagged_older_than")
	}

	// Negative keep_latest_n
	c5 := DefaultConfig()
	c5.Images.KeepLatestN = -1
	if err := c5.Validate(); err == nil {
		t.Errorf("expected error for negative keep_latest_n")
	}

	// Negative remove_unused_older_than
	c6 := DefaultConfig()
	c6.Volumes.RemoveUnusedOlderThan = -1 * time.Hour
	if err := c6.Validate(); err == nil {
		t.Errorf("expected error for negative remove_unused_older_than")
	}

	// Negative build_cache keep_duration
	c7 := DefaultConfig()
	c7.BuildCache.KeepDuration = -24 * time.Hour
	if err := c7.Validate(); err == nil {
		t.Errorf("expected error for negative keep_duration")
	}

	// Negative build_cache max_cache_bytes
	c8 := DefaultConfig()
	c8.BuildCache.MaxCacheBytes = -1024
	if err := c8.Validate(); err == nil {
		t.Errorf("expected error for negative max_cache_bytes")
	}

	// Ensure LoadConfig rejects invalid YAML
	tmpDir := t.TempDir()
	invalidYamlPath := filepath.Join(tmpDir, "invalid.yaml")
	if err := os.WriteFile(invalidYamlPath, []byte("interval: -5m\n"), 0644); err != nil {
		t.Fatalf("failed to write invalid yaml: %v", err)
	}
	if _, err := LoadConfig(invalidYamlPath); err == nil {
		t.Errorf("expected LoadConfig to fail on invalid config")
	}
}
