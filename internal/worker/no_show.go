package worker

import (
	"context"
	"log"
	"time"

	"turgunov-queue/internal/service"
)

type NoShowWorker struct {
	Service       *service.QueueService
	Interval      time.Duration
	NoShowMinutes int
	OnUpdated     func(branchID int64)
}

func (w *NoShowWorker) Start(ctx context.Context) {
	if w.Interval <= 0 {
		w.Interval = time.Minute
	}
	ticker := time.NewTicker(w.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			branchIDs, err := w.Service.AutoMarkNoShow(ctx, w.NoShowMinutes)
			if err != nil {
				log.Printf("no-show worker error: %v", err)
				continue
			}
			if w.OnUpdated != nil {
				seen := map[int64]struct{}{}
				for _, id := range branchIDs {
					if _, ok := seen[id]; ok {
						continue
					}
					seen[id] = struct{}{}
					w.OnUpdated(id)
				}
			}
		}
	}
}
