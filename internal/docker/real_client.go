package docker

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/volume"
	"github.com/docker/docker/client"
)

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
	containers, _ := r.cli.ContainerList(ctx, container.ListOptions{All: true})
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
	containers, _ := r.cli.ContainerList(ctx, container.ListOptions{All: true})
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
		isAnon := len(v.Name) == 64 && !strings.Contains(v.Name, "_") && !strings.Contains(v.Name, "-")
		results = append(results, VolumeSummary{
			Name:      v.Name,
			Driver:    v.Driver,
			CreatedAt: time.Now(), // Default fallback
			InUse:     usedVolumes[v.Name],
			Anonymous: isAnon,
			Labels:    v.Labels,
		})
	}
	return results, nil
}

func (r *RealClient) RemoveVolume(ctx context.Context, name string, force bool) error {
	return r.cli.VolumeRemove(ctx, name, force)
}

func (r *RealClient) ListBuildCache(ctx context.Context) ([]BuildCacheSummary, error) {
	report, err := r.cli.BuildCachePrune(ctx, types.BuildCachePruneOptions{
		All: false,
	})
	if err != nil {
		return nil, err
	}
	return []BuildCacheSummary{
		{
			ID:   "build-cache",
			Size: int64(report.SpaceReclaimed),
		},
	}, nil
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
