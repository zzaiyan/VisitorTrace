package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/zzaiyan/VisitorTrace/internal/backup"
	"github.com/zzaiyan/VisitorTrace/internal/config"
)

func TestAutoBackupScheduleAndHotReload(t *testing.T) {
	app, db, _ := testAdminServer(t)
	ctx, stop := context.WithCancel(t.Context())
	done := app.StartAutoBackups(ctx)
	defer func() { stop(); <-done }()
	cookie, csrf := loginAdmin(t, app)
	save := func(token, hours, keep string, enabled bool) *httptest.ResponseRecorder {
		f := url.Values{"csrf": {token}, "interval_hours": {hours}, "keep": {keep}, "password": {"correct horse"}}
		if enabled {
			f.Set("enabled", "on")
		}
		r := httptest.NewRequest("POST", "/admin/settings/auto-backup", strings.NewReader(f.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		app.Handler().ServeHTTP(w, r)
		return w
	}
	if app.Config.AutoBackup.Enabled || app.Config.AutoBackup.IntervalHours != 24 || app.Config.AutoBackup.Keep != 7 {
		t.Fatal("schedule must be opt-in")
	}
	if w := save("", "6", "4", true); w.Code != http.StatusForbidden {
		t.Fatal(w.Code)
	}
	for _, bad := range [][2]string{{"0", "4"}, {"721", "4"}, {"2", "0"}, {"6", "366"}, {"abc", "5"}} {
		if w := save(csrf, bad[0], bad[1], true); !strings.Contains(w.Header().Get("Location"), "error=") {
			t.Fatalf("accepted invalid schedule %v", bad)
		}
	}
	if app.effectiveSettings().AutoBackup.Enabled {
		t.Fatal("invalid schedule took effect")
	}
	if w := save(csrf, "6", "4", true); !strings.Contains(w.Header().Get("Location"), "saved=auto-backup") {
		t.Fatal(w.Code, w.Header())
	}
	deadline := time.Now().Add(10 * time.Second)
	for app.backupNext.Load() == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	next := app.backupNext.Load()
	if next == nil || time.Until(*next) < 5*time.Hour || time.Until(*next) > 6*time.Hour {
		t.Fatal("unexpected next run", next)
	}
	saved, err := config.Load(app.ConfigPath)
	if err != nil || saved.AutoBackup != (config.BackupSchedule{Enabled: true, IntervalHours: 6, Keep: 4}) || app.settingsRestartPending() {
		t.Fatal("save did not apply immediately", err)
	}
	archives, err := backup.List(saved.BackupDir)
	if err != nil || len(archives) != 1 || !archives[0].Automatic || !archives[0].HasChecksum {
		t.Fatal("missing automatic backup", err)
	}
	restarted := New(saved, db)
	restarted.ConfigPath = app.ConfigPath
	due := restarted.backupCycle(ctx, time.Now())
	if !due.Equal(archives[0].ModifiedAt.Add(6 * time.Hour)) {
		t.Fatal("restart shifted schedule")
	}
	if err := os.Chtimes(archives[0].Path, time.Now(), time.Now().Add(-48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	restarted.restoreActive = true
	now := time.Now()
	if !restarted.backupCycle(ctx, now).Equal(now.Add(time.Minute)) {
		t.Fatal("ran while restore pending")
	}
	restarted.restoreActive = false
	restarted.backupCycle(ctx, time.Now())
	if w := save(csrf, "24", "1", false); w.Code != 303 {
		t.Fatal(w.Code)
	}
	if !app.backupCycle(ctx, time.Now()).IsZero() {
		t.Fatal("disabled schedule ran")
	}
	archives, err = backup.List(saved.BackupDir)
	if err != nil || len(archives) != 2 {
		t.Fatal("missed intervals must create one backup and disabling must not prune", err)
	}
}
