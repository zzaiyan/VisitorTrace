package backup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zzaiyan/VisitorTrace/internal/config"
	"github.com/zzaiyan/VisitorTrace/internal/store"
)

func TestCreateAndRestore(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	cfg := config.Default(dataDir)
	configPath := filepath.Join(dir, "config.json")
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	st, err := store.Initialize(ctx, cfg.DatabasePath, "original-password-hash")
	if err != nil {
		t.Fatalf("Initialize() error = %v", err)
	}
	site, err := st.CreateSite(ctx, store.CreateSiteParams{Name: "Before backup", AllowedOrigins: []string{"https://example.com"}})
	if err != nil {
		t.Fatalf("CreateSite() error = %v", err)
	}
	now := time.Date(2026, time.July, 22, 3, 30, 0, 0, time.UTC)
	result, err := Create(ctx, st, configPath, cfg.BackupDir, 3, now)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := VerifyArchiveChecksum(result.Path); err != nil {
		t.Fatalf("VerifyArchiveChecksum() error = %v", err)
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE sites SET name = 'After backup' WHERE id = ?`, site.ID); err != nil {
		t.Fatalf("mutate database: %v", err)
	}
	if err := st.CreateAdministratorSession(ctx, make([]byte, 32), make([]byte, 32), now, now.Add(time.Hour)); err != nil {
		t.Fatalf("CreateAdministratorSession() error = %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	manifest, err := Restore(ctx, result.Path, cfg.DatabasePath)
	if err != nil {
		t.Fatalf("Restore() error = %v", err)
	}
	if manifest.SchemaVersion == 0 || !manifest.CreatedAt.Equal(now) {
		t.Fatalf("Restore() manifest = %#v", manifest)
	}
	restored, err := store.OpenExisting(ctx, cfg.DatabasePath)
	if err != nil {
		t.Fatalf("OpenExisting() error = %v", err)
	}
	defer restored.Close()
	got, err := restored.GetSite(ctx, site.ID)
	if err != nil {
		t.Fatalf("GetSite() error = %v", err)
	}
	if got.Name != "Before backup" {
		t.Fatalf("restored Site name = %q", got.Name)
	}
	var sessions int
	if err := restored.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM administrator_sessions`).Scan(&sessions); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if sessions != 0 {
		t.Fatalf("restored sessions = %d, want 0", sessions)
	}
}

func TestPendingRestoreAppliesAfterRestart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg := config.Default(filepath.Join(dir, "data"))
	configPath := filepath.Join(dir, "config.json")
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	st, err := store.Initialize(ctx, cfg.DatabasePath, "test-hash")
	if err != nil {
		t.Fatal(err)
	}
	site, err := st.CreateSite(ctx, store.CreateSiteParams{Name: "Before restore", AllowedOrigins: []string{"https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := Create(ctx, st, configPath, cfg.BackupDir, 3, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE sites SET name = 'After restore' WHERE id = ?`, site.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ScheduleRestore(cfg.DataDir, cfg.BackupDir, result.Path, filepath.Join(cfg.BackupDir, "pre-restore", "safety.vtbackup"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := ApplyPendingRestore(ctx, cfg.DataDir, cfg.BackupDir, cfg.DatabasePath); err != nil || !ok {
		t.Fatalf("ApplyPendingRestore() = applied %v, error %v", ok, err)
	}
	restored, err := store.OpenExisting(ctx, cfg.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	got, err := restored.GetSite(ctx, site.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Before restore" {
		t.Fatalf("pending restore site name = %q", got.Name)
	}
	if _, ok, err := ApplyPendingRestore(ctx, cfg.DataDir, cfg.BackupDir, cfg.DatabasePath); err != nil || ok {
		t.Fatalf("second ApplyPendingRestore() = applied %v, error %v", ok, err)
	}
}

func TestArchiveChecksumDetectsTampering(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg := config.Default(filepath.Join(dir, "data"))
	configPath := filepath.Join(dir, "config.json")
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	st, err := store.Initialize(ctx, cfg.DatabasePath, "test-hash")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	result, err := Create(ctx, st, configPath, cfg.BackupDir, 3, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(result.Path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("tampered"); err != nil {
		t.Fatal(err)
	}
	_ = file.Close()
	if err := VerifyArchiveChecksum(result.Path); err == nil || !strings.Contains(err.Error(), "mismatch") {
		t.Fatalf("VerifyArchiveChecksum() error = %v", err)
	}
}

func TestCreatePrunesOldBackups(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg := config.Default(filepath.Join(dir, "data"))
	configPath := filepath.Join(dir, "config.json")
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	st, err := store.Initialize(ctx, cfg.DatabasePath, "test-hash")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	base := time.Date(2026, time.July, 22, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 4; i++ {
		if _, err := Create(ctx, st, configPath, cfg.BackupDir, 3, base.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatalf("Create(%d) error = %v", i, err)
		}
	}
	archives, err := filepath.Glob(filepath.Join(cfg.BackupDir, "*.vtbackup"))
	if err != nil {
		t.Fatal(err)
	}
	if len(archives) != 3 {
		t.Fatalf("retained archives = %d, want 3", len(archives))
	}
}

func TestAutomaticRetentionIsIndependent(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	cfg := config.Default(dir)
	path := filepath.Join(dir, "config.json")
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	st, err := store.Initialize(ctx, cfg.DatabasePath, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now()
	manual, err := CreateTracked(ctx, st, path, cfg.BackupDir, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	first, err := CreateAutomatic(ctx, st, path, cfg.BackupDir, 2, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateAutomatic(ctx, st, path+".missing", cfg.BackupDir, 1, now.Add(time.Minute)); err == nil {
		t.Fatal("missing configuration should abort")
	}
	if _, err := ValidateArchive(ctx, first.Path); err != nil {
		t.Fatal("failed attempt pruned last good copy", err)
	}
	second, err := CreateAutomatic(ctx, st, path, cfg.BackupDir, 1, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{first.Path, first.Path + ".sha256"} {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatal("retention did not clean up archive pair", name)
		}
	}
	if _, err := ValidateArchive(ctx, manual.Path); err != nil {
		t.Fatal("manual backup affected", err)
	}
	if _, err := CreateTracked(ctx, st, path, cfg.BackupDir, 1, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateArchive(ctx, second.Path); err != nil {
		t.Fatal("scheduled backup affected", err)
	}
	resolved, err := Resolve(cfg.BackupDir, filepath.Base(second.Path))
	if err != nil || resolved != second.Path {
		t.Fatal("automatic backup cannot be selected for restore", err)
	}
	if _, err := Restore(ctx, resolved, filepath.Join(t.TempDir(), "restore.db")); err != nil {
		t.Fatal("restore failed", err)
	}
}
