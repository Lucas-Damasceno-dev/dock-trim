package docker

import (
	"context"
	"time"
)

// ContainerSummary holds simplified container info for rule evaluation
type ContainerSummary struct {
	ID       string
	Names    []string
	Image    string
	State    string // "running", "exited", "created", "dead", "paused"
	Status   string
	Created  time.Time
	ExitCode int
	SizeRw   int64
	Labels   map[string]string
}

// ImageSummary holds simplified image info for rule evaluation
type ImageSummary struct {
	ID       string
	RepoTags []string
	Created  time.Time
	Size     int64
	Dangling bool
	InUse    bool
	Labels   map[string]string
}

// VolumeSummary holds simplified volume info
type VolumeSummary struct {
	Name      string
	Driver    string
	CreatedAt time.Time
	Size      int64
	InUse     bool
	Anonymous bool
	Labels    map[string]string
}

// BuildCacheSummary holds build cache stats
type BuildCacheSummary struct {
	ID         string
	Type       string
	Size       int64
	Created    time.Time
	LastUsedAt time.Time
	InUse      bool
	Shared     bool
}

// DockerClient is an interface decoupling the cleaner from the live docker socket
type DockerClient interface {
	Ping(ctx context.Context) error
	ListContainers(ctx context.Context) ([]ContainerSummary, error)
	RemoveContainer(ctx context.Context, id string, force bool) error
	ListImages(ctx context.Context) ([]ImageSummary, error)
	RemoveImage(ctx context.Context, id string, force bool) error
	ListVolumes(ctx context.Context) ([]VolumeSummary, error)
	RemoveVolume(ctx context.Context, name string, force bool) error
	ListBuildCache(ctx context.Context) ([]BuildCacheSummary, error)
	PruneBuildCache(ctx context.Context, keepDuration time.Duration, pruneAll bool) (int64, error)
	Close() error
}
