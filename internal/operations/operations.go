package operations

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/zzaiyan/VisitorTrace/internal/backup"
	"github.com/zzaiyan/VisitorTrace/internal/buildinfo"
	"github.com/zzaiyan/VisitorTrace/internal/config"
	"github.com/zzaiyan/VisitorTrace/internal/store"
)

type FileStatus struct {
	Exists     bool
	Name       string
	Size       int64
	ModifiedAt time.Time
	Stale      bool
}

type TaskStatus struct {
	Provider    string
	Operation   string
	State       string
	StartedAt   time.Time
	CompletedAt *time.Time
	Summary     string
}

type Snapshot struct {
	Version       string
	Commit        string
	BuildTime     string
	StartedAt     time.Time
	Uptime        time.Duration
	SQLiteVersion string
	SchemaVersion int
	DatabaseSize  int64
	DiskAvailable uint64
	DiskTotal     uint64
	DiskLow       bool
	GeoIP         FileStatus
	GeoIPReady    int
	GeoIPSelected int
	Backup        FileStatus
	Tasks         []TaskStatus
	Warnings      []string
}

func Collect(ctx context.Context, cfg config.Config, st *store.Store, startedAt, now time.Time) Snapshot {
	now = now.UTC()
	result := Snapshot{
		Version: buildinfo.Version, Commit: buildinfo.Commit, BuildTime: buildinfo.BuildTime,
		StartedAt: startedAt.UTC(), Uptime: now.Sub(startedAt.UTC()),
	}
	result.DatabaseSize = sqliteFilesSize(cfg.DatabasePath)
	result.SQLiteVersion, _ = st.SQLiteVersion(ctx)
	result.SchemaVersion, _ = st.SchemaVersion(ctx)
	result.DiskAvailable, result.DiskTotal, _ = diskSpace(cfg.DataDir)
	result.DiskLow = result.DiskTotal > 0 && (result.DiskAvailable < 1<<30 || result.DiskAvailable*100/result.DiskTotal < 5)
	if result.DiskLow {
		result.Warnings = append(result.Warnings, "disk_low")
	}
	providers := map[string]string{}
	for _, dataset := range cfg.SelectedGeoIPDatasets() {
		providers[dataset.Operation] = dataset.Provider
		result.GeoIPSelected++
		if dataset.Online {
			if cfg.OnlineServices[dataset.Provider].Key != "" {
				result.GeoIPReady++
			}
			continue
		}
		file := fileStatus(dataset.Path)
		if !file.Exists {
			continue
		}
		result.GeoIPReady++
		result.GeoIP.Size += file.Size
		if file.ModifiedAt.After(result.GeoIP.ModifiedAt) {
			result.GeoIP.ModifiedAt = file.ModifiedAt
		}
		if now.Sub(file.ModifiedAt) > 35*24*time.Hour {
			result.GeoIP.Stale = true
		}
	}
	result.GeoIP.Exists = result.GeoIPReady > 0
	if result.GeoIPReady < result.GeoIPSelected {
		result.Warnings = append(result.Warnings, "geoip_missing")
	}
	if result.GeoIP.Stale {
		result.Warnings = append(result.Warnings, "geoip_stale")
	}
	archives, listErr := backup.List(cfg.BackupDir)
	var lastAuto time.Time
	for _, a := range archives {
		if a.Automatic && !a.HasChecksum {
			continue
		}
		if !result.Backup.Exists {
			result.Backup = FileStatus{Exists: true, Name: a.Name, ModifiedAt: a.ModifiedAt, Size: a.Size}
		}
		if a.Automatic {
			lastAuto = a.ModifiedAt
			break
		}
	}
	switch {
	case listErr != nil:
		result.Warnings = append(result.Warnings, "backup_failed")
	case !result.Backup.Exists:
		result.Warnings = append(result.Warnings, "backup_missing")
	case cfg.AutoBackup.Enabled:
		// Manual copies cannot hide a missed schedule. Allow one retry window.
		if (lastAuto.IsZero() && result.Uptime > 15*time.Minute) || (!lastAuto.IsZero() && now.Sub(lastAuto) > time.Duration(cfg.AutoBackup.IntervalHours)*time.Hour+15*time.Minute) {
			result.Warnings = append(result.Warnings, "auto_overdue")
		}
	case now.Sub(result.Backup.ModifiedAt) > 48*time.Hour:
		result.Backup.Stale = true
		result.Warnings = append(result.Warnings, "backup_stale")
	}
	statuses, err := st.OperationStatuses(ctx)
	if err == nil {
		for _, item := range statuses {
			if strings.HasPrefix(item.Operation, "geoip_") && providers[item.Operation] == "" {
				continue
			}
			state := "running"
			if item.Succeeded != nil {
				state = "success"
				if !*item.Succeeded {
					state = "failed"
					if item.Operation != "auto_backup" || cfg.AutoBackup.Enabled {
						result.Warnings = append(result.Warnings, item.Operation+"_failed")
					}
				} else if item.Operation == "cleanup" && item.Summary == "pageviews=0 registrations=0 sessions=0" {
					// Retain the heartbeat in SQLite without filling the activity table.
					continue
				}
			}
			result.Tasks = append(result.Tasks, TaskStatus{Operation: item.Operation, Provider: providers[item.Operation], State: state, StartedAt: item.StartedAt, CompletedAt: item.CompletedAt, Summary: item.Summary})
		}
		// failed, running, success, then newest first within each group.
		sort.SliceStable(result.Tasks, func(i, j int) bool {
			a, b := result.Tasks[i], result.Tasks[j]
			if a.State != b.State {
				return a.State < b.State
			}
			return a.StartedAt.After(b.StartedAt)
		})
	}
	if now.Sub(startedAt.UTC()) > 5*time.Minute && cleanupIsStale(statuses, now) {
		result.Warnings = append(result.Warnings, "cleanup_stale")
	}
	return result
}

func sqliteFilesSize(path string) int64 {
	var size int64
	for _, candidate := range []string{path, path + "-wal", path + "-shm"} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			size += info.Size()
		}
	}
	return size
}

func fileStatus(path string) FileStatus {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return FileStatus{Name: filepath.Base(path)}
	}
	return FileStatus{Exists: true, Name: info.Name(), Size: info.Size(), ModifiedAt: info.ModTime().UTC()}
}

func cleanupIsStale(statuses []store.OperationStatus, now time.Time) bool {
	for _, item := range statuses {
		if item.Operation != "cleanup" {
			continue
		}
		if item.CompletedAt == nil {
			return now.Sub(item.StartedAt) > 2*time.Hour
		}
		return now.Sub(*item.CompletedAt) > 2*time.Hour
	}
	return true
}
