package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Interval   time.Duration    `yaml:"interval"`
	DryRun     bool             `yaml:"dry_run"`
	LogFormat  string           `yaml:"log_format"`
	Containers ContainersConfig `yaml:"containers"`
	Images     ImagesConfig     `yaml:"images"`
	Volumes    VolumesConfig    `yaml:"volumes"`
	BuildCache BuildCacheConfig `yaml:"build_cache"`
}

type ContainersConfig struct {
	Enabled                bool          `yaml:"enabled"`
	RemoveStoppedOlderThan time.Duration `yaml:"remove_stopped_older_than"`
	RemoveExitedNonZero    bool          `yaml:"remove_exited_non_zero"`
	ExcludeNames           []string      `yaml:"exclude_names"`
	ExcludeLabels          []string      `yaml:"exclude_labels"`
}

type ImagesConfig struct {
	Enabled                 bool          `yaml:"enabled"`
	RemoveDangling          bool          `yaml:"remove_dangling"`
	RemoveUntaggedOlderThan time.Duration `yaml:"remove_untagged_older_than"`
	KeepLatestN             int           `yaml:"keep_latest_n"`
	ExcludePatterns         []string      `yaml:"exclude_patterns"`
}

type VolumesConfig struct {
	Enabled               bool          `yaml:"enabled"`
	RemoveAnonymousOnly   bool          `yaml:"remove_anonymous_only"`
	RemoveUnusedOlderThan time.Duration `yaml:"remove_unused_older_than"`
	ExcludeNames          []string      `yaml:"exclude_names"`
}

type BuildCacheConfig struct {
	Enabled       bool          `yaml:"enabled"`
	KeepDuration  time.Duration `yaml:"keep_duration"`
	MaxCacheBytes int64         `yaml:"max_cache_bytes"`
	PruneAll      bool          `yaml:"prune_all"`
}

// DefaultConfig returns a safe default configuration
func DefaultConfig() *Config {
	return &Config{
		Interval:  6 * time.Hour,
		DryRun:    false,
		LogFormat: "text",
		Containers: ContainersConfig{
			Enabled:                true,
			RemoveStoppedOlderThan: 24 * time.Hour,
			RemoveExitedNonZero:    true,
			ExcludeNames:           []string{"postgres", "redis", "mysql", "k8s_*"},
			ExcludeLabels:          []string{"dock-trim.keep=true", "preserve=true"},
		},
		Images: ImagesConfig{
			Enabled:                 true,
			RemoveDangling:          true,
			RemoveUntaggedOlderThan: 72 * time.Hour,
			KeepLatestN:             3,
			ExcludePatterns:         []string{"base-*", "production*"},
		},
		Volumes: VolumesConfig{
			Enabled:               true,
			RemoveAnonymousOnly:   true,
			RemoveUnusedOlderThan: 48 * time.Hour,
			ExcludeNames:          []string{"*_data", "*_db"},
		},
		BuildCache: BuildCacheConfig{
			Enabled:       true,
			KeepDuration:  168 * time.Hour,         // 7 days
			MaxCacheBytes: 10 * 1024 * 1024 * 1024, // 10 GB
			PruneAll:      false,
		},
	}
}

// Validate checks if the configuration values are within acceptable bounds
func (c *Config) Validate() error {
	if c.Interval <= 0 {
		return fmt.Errorf("invalid interval %v: interval must be positive", c.Interval)
	}
	if c.Containers.RemoveStoppedOlderThan < 0 {
		return fmt.Errorf("invalid remove_stopped_older_than %v: duration cannot be negative", c.Containers.RemoveStoppedOlderThan)
	}
	if c.Images.RemoveUntaggedOlderThan < 0 {
		return fmt.Errorf("invalid remove_untagged_older_than %v: duration cannot be negative", c.Images.RemoveUntaggedOlderThan)
	}
	if c.Images.KeepLatestN < 0 {
		return fmt.Errorf("invalid keep_latest_n %d: count cannot be negative", c.Images.KeepLatestN)
	}
	if c.Volumes.RemoveUnusedOlderThan < 0 {
		return fmt.Errorf("invalid remove_unused_older_than %v: duration cannot be negative", c.Volumes.RemoveUnusedOlderThan)
	}
	if c.BuildCache.KeepDuration < 0 {
		return fmt.Errorf("invalid build_cache keep_duration %v: duration cannot be negative", c.BuildCache.KeepDuration)
	}
	if c.BuildCache.MaxCacheBytes < 0 {
		return fmt.Errorf("invalid build_cache max_cache_bytes %d: bytes cannot be negative", c.BuildCache.MaxCacheBytes)
	}
	return nil
}

// LoadConfig reads YAML from filePath or returns defaults if empty
func LoadConfig(filePath string) (*Config, error) {
	cfg := DefaultConfig()
	if filePath == "" {
		return cfg, cfg.Validate()
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, cfg.Validate()
		}
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("invalid YAML in %s: %w", filePath, err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return cfg, nil
}

// SaveDefaultConfig writes sample config to a target path
func SaveDefaultConfig(filePath string) error {
	cfg := DefaultConfig()
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(filePath, data, 0644)
}
