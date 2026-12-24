package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"zee-mirror/internal/domain"
	"zee-mirror/internal/downloader"
	"zee-mirror/pkg/utils"

	"github.com/shirou/gopsutil/v4/disk"
)

// minFreeSpace stays free, because a full disk also breaks the database.
const minFreeSpace = 2 << 30

var (
	errDiskFull    = fmt.Errorf("%w: not enough disk space", domain.ErrStorage)
	diskUsage      = disk.Usage // replaced in tests
	diskCheckEvery = 2 * time.Second
)

var (
	quotaCacheMu    sync.Mutex
	quotaCacheUsed  uint64
	quotaCacheAt    time.Time
	quotaCacheValid bool
)

// quotaUsed sums file sizes under root, cached for a minute because walking
// a proot filesystem is slow. It is the quota view of disk usage: on hosts
// with a volume quota (Altare: 15 GiB) df reports the host disk instead.
func quotaUsed(root string) uint64 {
	quotaCacheMu.Lock()
	defer quotaCacheMu.Unlock()
	if quotaCacheValid && time.Since(quotaCacheAt) < time.Minute {
		return quotaCacheUsed
	}
	var total uint64
	_ = filepath.WalkDir(filepath.Clean(root), func(_ string, d fs.DirEntry, err error) error { // #nosec G703 -- operator-configured quota path (DISK_QUOTA_PATH), read-only size walk
		if err != nil {
			return nil
		}
		if d.Type().IsRegular() {
			if info, err := d.Info(); err == nil && info.Size() > 0 {
				total += uint64(info.Size()) // #nosec G115 -- size checked positive
			}
		}
		return nil
	})
	quotaCacheUsed, quotaCacheAt, quotaCacheValid = total, time.Now(), true
	return total
}

// diskStats returns zeros if the disk cannot be read. When DISK_QUOTA_GB is
// set, usage is measured against that quota by summing DISK_QUOTA_PATH
// (default /root) instead of trusting df, which lies inside proot quotas.
func (s *BotService) diskStats() disk.UsageStat {
	if gb, err := strconv.ParseFloat(os.Getenv("DISK_QUOTA_GB"), 64); err == nil && gb > 0 {
		root := os.Getenv("DISK_QUOTA_PATH")
		if root == "" {
			root = "/root"
		}
		total := uint64(gb * (1 << 30))
		used := quotaUsed(root)
		free := uint64(0)
		if used < total {
			free = total - used
		}
		return disk.UsageStat{
			Path:        root,
			Total:       total,
			Used:        used,
			Free:        free,
			UsedPercent: float64(used) / float64(total) * 100,
		}
	}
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
		return fmt.Errorf("%w: %s needed, %s kept free, %s left on the disk", errDiskFull,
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
