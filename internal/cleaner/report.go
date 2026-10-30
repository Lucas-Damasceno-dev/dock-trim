package cleaner

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/dustin/go-humanize"
)

type ActionType string

const (
	ActionContainer ActionType = "CONTAINER"
	ActionImage     ActionType = "IMAGE"
	ActionVolume    ActionType = "VOLUME"
	ActionCache     ActionType = "BUILD_CACHE"
)

type RemovedItem struct {
	Type   ActionType `json:"type"`
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Size   int64      `json:"size_bytes"`
	Reason string     `json:"reason"`
}

type Report struct {
	mu                  sync.Mutex
	StartTime           time.Time     `json:"start_time"`
	Duration            time.Duration `json:"duration_ms"`
	DryRun              bool          `json:"dry_run"`
	Items               []RemovedItem `json:"items"`
	TotalBytesReclaimed int64         `json:"total_bytes_reclaimed"`
	ContainersCount     int           `json:"containers_count"`
	ImagesCount         int           `json:"images_count"`
	VolumesCount        int           `json:"volumes_count"`
	BuildCacheReclaimed int64         `json:"build_cache_reclaimed_bytes"`
	Errors              []string      `json:"errors,omitempty"`
}

func (r *Report) AddItem(item RemovedItem) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.Items = append(r.Items, item)
	r.TotalBytesReclaimed += item.Size

	switch item.Type {
	case ActionContainer:
		r.ContainersCount++
	case ActionImage:
		r.ImagesCount++
	case ActionVolume:
		r.VolumesCount++
	case ActionCache:
		r.BuildCacheReclaimed += item.Size
	}
}

func (r *Report) AddError(err string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.Errors = append(r.Errors, err)
}

func (r *Report) RenderText() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	var sb strings.Builder

	mode := "EXECUTED"
	if r.DryRun {
		mode = "DRY-RUN (Simulated)"
	}

	sb.WriteString(fmt.Sprintf("\n🧹 dock-trim Prune Report [%s]\n", mode))
	sb.WriteString(strings.Repeat("=", 60) + "\n")
	sb.WriteString(fmt.Sprintf("Duration: %v | Total Reclaimed: %s\n\n", r.Duration.Round(time.Millisecond), humanize.Bytes(uint64(r.TotalBytesReclaimed))))

	if len(r.Items) == 0 {
		sb.WriteString("✨ System is clean! No eligible items found for pruning.\n")
	} else {
		sb.WriteString(fmt.Sprintf("%-12s %-20s %-12s %s\n", "TYPE", "TARGET", "SIZE", "REASON"))
		sb.WriteString(strings.Repeat("-", 60) + "\n")
		for _, item := range r.Items {
			name := item.Name
			if len(name) > 18 {
				name = name[:15] + "..."
			}
			sizeStr := humanize.Bytes(uint64(item.Size))
			if item.Size == 0 {
				sizeStr = "-"
			}
			sb.WriteString(fmt.Sprintf("%-12s %-20s %-12s %s\n", item.Type, name, sizeStr, item.Reason))
		}
		sb.WriteString(strings.Repeat("-", 60) + "\n")
		sb.WriteString(fmt.Sprintf("Summary: %d containers, %d images, %d volumes, %s build cache\n",
			r.ContainersCount, r.ImagesCount, r.VolumesCount, humanize.Bytes(uint64(r.BuildCacheReclaimed))))
	}

	if len(r.Errors) > 0 {
		sb.WriteString("\n⚠️  Warnings/Errors encountered:\n")
		for _, e := range r.Errors {
			sb.WriteString(fmt.Sprintf("  - %s\n", e))
		}
	}
	sb.WriteString("\n")
	return sb.String()
}

func (r *Report) RenderJSON() (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}
