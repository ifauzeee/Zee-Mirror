package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"zee-mirror/internal/domain"
	"zee-mirror/internal/downloader"
	"zee-mirror/pkg/utils"

	"github.com/shirou/gopsutil/v3/disk"
)

// minFreeSpace stays free, because a full disk also breaks the database.
const minFreeSpace = 2 << 30

var (
	errDiskFull    = fmt.Errorf("%w: not enough disk space", domain.ErrStorage)
	diskUsage      = disk.Usage // replaced in tests
	diskCheckEvery = 2 * time.Second
)

// diskStats returns zeros if the disk cannot be read.
func (s *BotService) diskStats() disk.UsageStat {
	if usage, err := diskUsage(s.TaskManager.DownloadDir); err == nil && usage != nil {
		return *usage
	}
	return disk.UsageStat{}
}

// checkDiskSpace reports whether need more bytes fit on the disk.
func (s *BotService) checkDiskSpace(need int64) error {
	stats := s.diskStats()
	free := int64(min(stats.Free, 1<<62)) // #nosec G115 -- limited to what fits
	if stats.Total > 0 && free < need+minFreeSpace {
		return fmt.Errorf("%w: need %s and %s must stay free, but only %s is left", errDiskFull,
			utils.FormatBytes(need), utils.FormatBytes(minFreeSpace), utils.FormatBytes(free))
	}
	return nil
}

// remainingSize is what a download still has to write, plus room for the archive or the extracted files.
func remainingSize(task *Task, up downloader.ProgressUpdate) int64 {
	if up.Total <= 0 {
		return 0
	}
	need := max(0, up.Total-up.Downloaded)
	if task.Zip || task.Unzip {
		need += up.Total
	}
	return need
}

// withDiskSpace runs work and stops it when the disk is nearly full. This also limits archives that
// extract to far more than their own size.
func (s *BotService) withDiskSpace(ctx context.Context, work func(context.Context, context.CancelCauseFunc) error) error {
	if err := s.checkDiskSpace(0); err != nil {
		return err
	}
	ctx, stop := context.WithCancelCause(ctx)
	var watcher sync.WaitGroup
	defer watcher.Wait()
	defer stop(nil)
	watcher.Go(func() {
		ticker := time.NewTicker(diskCheckEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := s.checkDiskSpace(0); err != nil {
					stop(err)
				}
			}
		}
	})

	err := work(ctx, stop)
	if cause := context.Cause(ctx); err != nil && errors.Is(cause, errDiskFull) {
		return cause
	}
	return err
}
