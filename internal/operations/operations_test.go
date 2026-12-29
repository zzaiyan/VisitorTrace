package operations

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zzaiyan/VisitorTrace/internal/config"
	"github.com/zzaiyan/VisitorTrace/internal/store"
)

func TestCollectReportsFilesAndTaskOutcomes(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg := config.Default(dir)
	st, err := store.Initialize(ctx, cfg.DatabasePath, "test-hash")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := os.WriteFile(cfg.GeoIPPath, []byte("geoip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfg.BackupDir, 0o700); err != nil {
		t.Fatal(err)
	}
	backupPath := filepath.Join(cfg.BackupDir, "visitortrace-test.vtbackup")
	if err := os.WriteFile(backupPath, []byte("backup"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.July, 22, 12, 0, 0, 0, time.UTC)
	for _, path := range []string{cfg.GeoIPPath, backupPath} {
		if err := os.Chtimes(path, now, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.StartOperation(ctx, "cleanup", now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.FinishOperation(ctx, "cleanup", now, true, "pageviews=2"); err != nil {
		t.Fatal(err)
	}
	snapshot := Collect(ctx, cfg, st, now.Add(-time.Hour), now)
	if snapshot.DatabaseSize == 0 || !snapshot.GeoIP.Exists || !snapshot.Backup.Exists || snapshot.Backup.Name != filepath.Base(backupPath) {
		t.Fatalf("Collect() = %#v", snapshot)
	}
	if len(snapshot.Tasks) != 1 || snapshot.Tasks[0].State != "success" {
		t.Fatalf("task statuses = %#v", snapshot.Tasks)
	}
	for _, warning := range snapshot.Warnings {
		if warning == "geoip_missing" || warning == "backup_missing" || warning == "cleanup_stale" {
			t.Fatalf("unexpected warning %q in %#v", warning, snapshot.Warnings)
		}
	}
}

func TestCollectTreatsSelectedOnlineGeoIPAsAvailable(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default(t.TempDir())
	cfg.GeoIPPreset = "basic"
	cfg.GeoIPBasicBackend = "ipinfo"
	cfg.OnlineServices = map[string]config.OnlineServiceConfig{"ipinfo": {Key: "token"}}
	st, err := store.Initialize(ctx, cfg.DatabasePath, "test-hash")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	snapshot := Collect(ctx, cfg, st, now, now)
	if snapshot.GeoIPReady != 1 || snapshot.GeoIPSelected != 1 || !snapshot.GeoIP.Exists {
		t.Fatalf("online GeoIP status = %#v", snapshot)
	}
	for _, warning := range snapshot.Warnings {
		if warning == "geoip_missing" || warning == "geoip_stale" {
			t.Fatalf("online provider produced %q warning", warning)
		}
	}
}

func TestScheduledBackupFreshnessAndTaskSelection(t *testing.T) {
	ctx := t.Context()
	cfg := config.Default(t.TempDir())
	cfg.AutoBackup = config.BackupSchedule{Enabled: true, IntervalHours: 168, Keep: 4}
	st, err := store.Initialize(ctx, cfg.DatabasePath, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := os.MkdirAll(cfg.BackupDir, 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	name := filepath.Join(cfg.BackupDir, "scheduled-20261201T000000.000000000Z.vtbackup")
	for _, file := range []string{name, name + ".sha256"} {
		if err := os.WriteFile(file, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	record := func(key, summary string, ok bool) {
		if err := st.StartOperation(ctx, key, now.Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
		if err := st.FinishOperation(ctx, key, now, ok, summary); err != nil {
			t.Fatal(err)
		}
	}
	record("cleanup", "pageviews=0 registrations=0 sessions=0", true)
	record("geoip_online_amap", "disabled", false)
	record("backup", "archive=sample", true)
	record("auto_backup", "permission denied", false)
	for _, hours := range []int{72, 169} {
		if err := os.Chtimes(name, now, now.Add(-time.Duration(hours)*time.Hour)); err != nil {
			t.Fatal(err)
		}
		snap := Collect(ctx, cfg, st, now.Add(-time.Hour), now)
		if len(snap.Tasks) != 2 || snap.Tasks[0].Operation != "auto_backup" || snap.Tasks[1].Operation != "backup" {
			t.Fatalf("task selection %v", snap.Tasks)
		}
		warnings := map[string]bool{}
		for _, w := range snap.Warnings {
			warnings[w] = true
		}
		if warnings["backup_stale"] || warnings["cleanup_stale"] || warnings["geoip_online_amap_failed"] || !warnings["auto_backup_failed"] || warnings["auto_overdue"] != (hours == 169) {
			t.Fatal(warnings)
		}
	}
}
