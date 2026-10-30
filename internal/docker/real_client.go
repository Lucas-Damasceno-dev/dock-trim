package docker

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/volume"
	"github.com/docker/docker/client"
)

var anonVolumeRegex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// IsAnonymousVolume verifies if a volume identifier matches the 64-char hex format of anonymous volumes
func IsAnonymousVolume(name string) bool {
	return anonVolumeRegex.MatchString(name)
}

// ParseVolumeCreatedAt safely parses volume creation timestamps
func ParseVolumeCreatedAt(createdAtStr string) time.Time {
	if createdAtStr == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, createdAtStr); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, createdAtStr); err == nil {
		return t
	}
	return time.Time{}
}

type RealClient struct {
	cli *client.Client
}

func NewRealClient() (*RealClient, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("failed to create docker client: %w", err)
	}
	return &RealClient{cli: cli}, nil
}

func (r *RealClient) Ping(ctx context.Context) error {
	_, err := r.cli.Ping(ctx)
	return err
}

func (r *RealClient) ListContainers(ctx context.Context) ([]ContainerSummary, error) {
	containers, err := r.cli.ContainerList(ctx, container.ListOptions{All: true, Size: true})
	if err != nil {
		return nil, err
	}

	var results []ContainerSummary
	for _, c := range containers {
		results = append(results, ContainerSummary{
			ID:      c.ID,
			Names:   c.Names,
			Image:   c.Image,
			State:   c.State,
			Status:  c.Status,
			Created: time.Unix(c.Created, 0),
			SizeRw:  c.SizeRw,
			Labels:  c.Labels,
		})
	}
	return results, nil
}

func (r *RealClient) RemoveContainer(ctx context.Context, id string, force bool) error {
	return r.cli.ContainerRemove(ctx, id, container.RemoveOptions{
		Force:         force,
		RemoveVolumes: false,
	})
}

func (r *RealClient) ListImages(ctx context.Context) ([]ImageSummary, error) {
	images, err := r.cli.ImageList(ctx, image.ListOptions{All: true})
	if err != nil {
		return nil, err
	}

	// Also get containers to know which images are currently in use
	containers, err := r.cli.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("failed to list containers for image usage: %w", err)
	}
	usedImageIDs := make(map[string]bool)
	for _, c := range containers {
		usedImageIDs[c.ImageID] = true
	}

	var results []ImageSummary
	for _, img := range images {
		dangling := len(img.RepoTags) == 0 || (len(img.RepoTags) == 1 && img.RepoTags[0] == "<none>:<none>")
		results = append(results, ImageSummary{
			ID:       img.ID,
			RepoTags: img.RepoTags,
			Created:  time.Unix(img.Created, 0),
			Size:     img.Size,
			Dangling: dangling,
			InUse:    usedImageIDs[img.ID],
			Labels:   img.Labels,
		})
	}
	return results, nil
}

func (r *RealClient) RemoveImage(ctx context.Context, id string, force bool) error {
	_, err := r.cli.ImageRemove(ctx, id, image.RemoveOptions{
		Force:         force,
		PruneChildren: true,
	})
	return err
}

func (r *RealClient) ListVolumes(ctx context.Context) ([]VolumeSummary, error) {
	volList, err := r.cli.VolumeList(ctx, volume.ListOptions{})
	if err != nil {
		return nil, err
	}

	// Inspect containers to check which volumes are mounted
	containers, err := r.cli.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("failed to list containers for volume usage: %w", err)
	}
	usedVolumes := make(map[string]bool)
	for _, c := range containers {
		for _, m := range c.Mounts {
			if m.Type == "volume" && m.Name != "" {
				usedVolumes[m.Name] = true
			}
		}
	}

	var results []VolumeSummary
	for _, v := range volList.Volumes {
		results = append(results, VolumeSummary{
			Name:      v.Name,
			Driver:    v.Driver,
			CreatedAt: ParseVolumeCreatedAt(v.CreatedAt),
			InUse:     usedVolumes[v.Name],
			Anonymous: IsAnonymousVolume(v.Name),
			Labels:    v.Labels,
		})
	}
	return results, nil
}

func (r *RealClient) RemoveVolume(ctx context.Context, name string, force bool) error {
	return r.cli.VolumeRemove(ctx, name, force)
}

func (r *RealClient) ListBuildCache(ctx context.Context) ([]BuildCacheSummary, error) {
	du, err := r.cli.DiskUsage(ctx, types.DiskUsageOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get disk usage for build cache: %w", err)
	}

	var results []BuildCacheSummary
	for _, bc := range du.BuildCache {
		if bc == nil {
			continue
		}
		var lastUsed time.Time
		if bc.LastUsedAt != nil {
			lastUsed = *bc.LastUsedAt
		}
		results = append(results, BuildCacheSummary{
			ID:         bc.ID,
			Type:       bc.Type,
			Size:       bc.Size,
			Created:    bc.CreatedAt,
			LastUsedAt: lastUsed,
			InUse:      bc.InUse,
			Shared:     bc.Shared,
		})
	}
	return results, nil
}

func (r *RealClient) PruneBuildCache(ctx context.Context, keepDuration time.Duration, pruneAll bool) (int64, error) {
	report, err := r.cli.BuildCachePrune(ctx, types.BuildCachePruneOptions{
		All: pruneAll,
	})
	if err != nil {
		return 0, err
	}
	return int64(report.SpaceReclaimed), nil
}

func (r *RealClient) Close() error {
	if r.cli != nil {
		return r.cli.Close()
	}
	return nil
}
