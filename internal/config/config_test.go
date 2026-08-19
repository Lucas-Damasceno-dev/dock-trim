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
