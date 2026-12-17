package cleaner

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestReport_ConcurrentRace(t *testing.T) {
	report := &Report{
		StartTime: time.Now(),
		DryRun:    true,
	}

	const goroutines = 100
	var wg sync.WaitGroup
	wg.Add(goroutines * 3)

	// Writer goroutines: AddItem
	for i := 0; i < goroutines; i++ {
		go func(idx int) {
			defer wg.Done()
			report.AddItem(RemovedItem{
				Type:   ActionContainer,
				ID:     fmt.Sprintf("c-%d", idx),
				Name:   fmt.Sprintf("container-%d", idx),
				Size:   1024,
				Reason: "test pruning",
			})
		}(i)
	}

	// Writer goroutines: AddError
	for i := 0; i < goroutines; i++ {
		go func(idx int) {
			defer wg.Done()
			report.AddError(fmt.Sprintf("simulated error %d", idx))
		}(i)
	}

	// Reader goroutines: RenderText and RenderJSON
	for i := 0; i < goroutines; i++ {
		go func(idx int) {
			defer wg.Done()
			if idx%2 == 0 {
				_ = report.RenderText()
			} else {
				_, _ = report.RenderJSON()
			}
		}(i)
	}

	wg.Wait()

	if report.ContainersCount != goroutines {
		t.Errorf("expected ContainersCount = %d, got %d", goroutines, report.ContainersCount)
	}
	if len(report.Errors) != goroutines {
		t.Errorf("expected Errors count = %d, got %d", goroutines, len(report.Errors))
	}
	if report.TotalBytesReclaimed != int64(goroutines*1024) {
		t.Errorf("expected TotalBytesReclaimed = %d, got %d", goroutines*1024, report.TotalBytesReclaimed)
	}
}

func TestReport_MultiByteRunes(t *testing.T) {
	report := &Report{
		StartTime: time.Now(),
		DryRun:    false,
	}

	report.AddItem(RemovedItem{
		Type:   ActionImage,
		ID:     "utf8-img",
		Name:   "🚀🔥docker-imagem-pesada-com-nome-longo",
		Size:   2048,
		Reason: "dangling image",
	})

	text := report.RenderText()
	if len(text) == 0 {
		t.Fatal("rendered text should not be empty")
	}

	jsonStr, err := report.RenderJSON()
	if err != nil {
		t.Fatalf("failed to render JSON: %v", err)
	}
	if len(jsonStr) == 0 {
		t.Fatal("JSON output should not be empty")
	}
}
