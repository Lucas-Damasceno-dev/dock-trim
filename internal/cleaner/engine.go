package cleaner

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Lucas-Damasceno-dev/dock-trim/internal/config"
	"github.com/Lucas-Damasceno-dev/dock-trim/internal/docker"
)

// SafeShortID removes "sha256:" prefix if present and bounds the length to min(12, len)
func SafeShortID(id string) string {
	clean := strings.TrimPrefix(id, "sha256:")
	if len(clean) <= 12 {
		return clean
	}
	return clean[:12]
}

type Engine struct {
	client docker.DockerClient
	cfg    *config.Config
}

func NewEngine(client docker.DockerClient, cfg *config.Config) *Engine {
	return &Engine{
		client: client,
		cfg:    cfg,
	}
}

// Run executes a pruning cycle with the configured parameters
func (e *Engine) Run(ctx context.Context, dryRun bool) (*Report, error) {
	start := time.Now()
	now := time.Now()
	report := &Report{
		StartTime: start,
		DryRun:    dryRun,
	}

	// 1. Prune Containers
	if e.cfg.Containers.Enabled {
		containers, err := e.client.ListContainers(ctx)
		if err != nil {
			report.AddError(fmt.Sprintf("failed to list containers: %v", err))
		} else {
			for _, c := range containers {
				shouldRemove, reason := ShouldRemoveContainer(c, e.cfg.Containers, now)
				if shouldRemove {
					name := SafeShortID(c.ID)
					if len(c.Names) > 0 {
						name = strings.TrimPrefix(c.Names[0], "/")
					}
					if !dryRun {
						if err := e.client.RemoveContainer(ctx, c.ID, false); err != nil {
							report.AddError(fmt.Sprintf("failed to remove container %s: %v", name, err))
							continue
						}
					}
					report.AddItem(RemovedItem{
						Type:   ActionContainer,
						ID:     SafeShortID(c.ID),
						Name:   name,
						Size:   c.SizeRw,
						Reason: reason,
					})
				}
			}
		}
	}

	// 2. Prune Images
	if e.cfg.Images.Enabled {
		images, err := e.client.ListImages(ctx)
		if err != nil {
			report.AddError(fmt.Sprintf("failed to list images: %v", err))
		} else {
			keepLatestIDs := ComputeKeepLatestImageIDs(images, e.cfg.Images.KeepLatestN)
			for _, img := range images {
				shouldRemove, reason := ShouldRemoveImageWithKeepList(img, e.cfg.Images, now, keepLatestIDs)
				if shouldRemove {
					tag := SafeShortID(img.ID)
					if len(img.RepoTags) > 0 {
						tag = img.RepoTags[0]
					}
					if !dryRun {
						if err := e.client.RemoveImage(ctx, img.ID, false); err != nil {
							report.AddError(fmt.Sprintf("failed to remove image %s: %v", tag, err))
							continue
						}
					}
					report.AddItem(RemovedItem{
						Type:   ActionImage,
						ID:     SafeShortID(img.ID),
						Name:   tag,
						Size:   img.Size,
						Reason: reason,
					})
				}
			}
		}
	}

	// 3. Prune Volumes
	if e.cfg.Volumes.Enabled {
		volumes, err := e.client.ListVolumes(ctx)
		if err != nil {
			report.AddError(fmt.Sprintf("failed to list volumes: %v", err))
		} else {
			for _, v := range volumes {
				shouldRemove, reason := ShouldRemoveVolume(v, e.cfg.Volumes, now)
				if shouldRemove {
					if !dryRun {
						if err := e.client.RemoveVolume(ctx, v.Name, false); err != nil {
							report.AddError(fmt.Sprintf("failed to remove volume %s: %v", v.Name, err))
							continue
						}
					}
					report.AddItem(RemovedItem{
						Type:   ActionVolume,
						ID:     v.Name,
						Name:   v.Name,
						Size:   v.Size,
						Reason: reason,
					})
				}
			}
		}
	}

	// 4. Prune Build Cache
	if e.cfg.BuildCache.Enabled {
		if !dryRun {
			reclaimed, err := e.client.PruneBuildCache(ctx, e.cfg.BuildCache.KeepDuration, e.cfg.BuildCache.PruneAll)
			if err != nil {
				report.AddError(fmt.Sprintf("failed to prune build cache: %v", err))
			} else if reclaimed > 0 {
				report.AddItem(RemovedItem{
					Type:   ActionCache,
					ID:     "buildkit",
					Name:   "Build Cache",
					Size:   reclaimed,
					Reason: "pruned build cache layers",
				})
			}
		} else {
			// In dry-run mode, query build cache stats
			cacheItems, err := e.client.ListBuildCache(ctx)
			if err != nil {
				report.AddError(fmt.Sprintf("failed to list build cache: %v", err))
			} else {
				for _, item := range cacheItems {
					if item.Size > 0 {
						report.AddItem(RemovedItem{
							Type:   ActionCache,
							ID:     SafeShortID(item.ID),
							Name:   "Build Cache (Estimated)",
							Size:   item.Size,
							Reason: "potential cache reclaim",
						})
					}
				}
			}
		}
	}

	report.Duration = time.Since(start)
	return report, nil
}
