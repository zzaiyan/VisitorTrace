package server

import (
	"context"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/zzaiyan/VisitorTrace/internal/backup"
	"github.com/zzaiyan/VisitorTrace/internal/config"
	"github.com/zzaiyan/VisitorTrace/internal/selfupdate"
)

const backupRetry = 15 * time.Minute

// StartAutoBackups runs one timer for this instance. The most recent automatic
// archive anchors the interval across restarts. Manual backups never move it.
func (s *Server) StartAutoBackups(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			next := s.backupCycle(ctx, time.Now().UTC())
			var due <-chan time.Time
			if !next.IsZero() {
				s.backupNext.Store(&next)
				due = time.After(time.Until(next))
			}
			select {
			case <-ctx.Done():
				return
			case <-s.backupWake:
			case <-due:
			}
			s.backupNext.Store(nil)
		}
	}()
	return done
}

func (s *Server) backupCycle(ctx context.Context, now time.Time) time.Time {
	plan := s.effectiveSettings().AutoBackup
	if !plan.Enabled || s.ConfigPath == "" {
		return time.Time{}
	}
	interval := time.Duration(plan.IntervalHours) * time.Hour
	archives, err := backup.List(s.Config.BackupDir)
	if err == nil {
		for _, a := range archives {
			if !a.Automatic || !a.HasChecksum {
				continue
			}
			if due := a.ModifiedAt.Add(interval); due.After(now) {
				return due
			}
			break
		}
		// Do not rotate an archive being validated or scheduled for restoration.
		if !s.restoreMu.TryLock() {
			return now.Add(time.Minute)
		}
		defer s.restoreMu.Unlock()
		if s.restoreActive || selfupdate.HasPending(s.Config.DataDir) {
			return now.Add(time.Minute)
		}
		if s.effectiveSettings().AutoBackup != plan {
			return time.Time{}
		}
		run, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		var result backup.Result
		result, err = backup.CreateAutomatic(run, s.Store, s.ConfigPath, s.Config.BackupDir, plan.Keep, now)
		if err == nil {
			s.logger.Info("automatic backup created", "archive", filepath.Base(result.Path), "keep", plan.Keep, "duration_ms", time.Since(now).Milliseconds())
			return time.Now().UTC().Add(interval)
		}
	}
	if ctx.Err() == nil {
		s.logger.Error("automatic backup failed", "error", err, "retry_in", backupRetry.String())
	}
	return time.Now().UTC().Add(backupRetry)
}

func (s *Server) adminSaveAutoBackup(w http.ResponseWriter, r *http.Request) {
	const target = "/admin/settings/maintenance"
	session, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if !s.validCSRF(r, session) {
		s.renderError(w, r, http.StatusForbidden, translate(adminLanguage(r), "err_csrf"))
		return
	}
	if s.ConfigPath == "" {
		s.redirectWithError(w, r, target, translate(adminLanguage(r), "err_config_path"))
		return
	}
	if !s.authorizeStepUp(w, r, session) {
		return
	}
	interval, e1 := strconv.Atoi(r.PostForm.Get("interval_hours"))
	keep, e2 := strconv.Atoi(r.PostForm.Get("keep"))
	enabled := r.PostForm.Get("enabled")
	plan := config.BackupSchedule{Enabled: enabled == "on", IntervalHours: interval, Keep: keep}
	if e1 != nil || e2 != nil || plan.Validate() != nil || (enabled != "" && enabled != "on") {
		s.redirectWithError(w, r, target, translate(adminLanguage(r), "auto_invalid"))
		return
	}
	s.configMu.Lock()
	defer s.configMu.Unlock()
	saved, err := s.savedSettings()
	if err == nil {
		if saved.AutoBackup == plan {
			s.redirect(w, r, target+"?saved=no-change", http.StatusSeeOther)
			return
		}
		saved.AutoBackup = plan
		err = config.Save(s.ConfigPath, saved)
	}
	if err != nil {
		s.logger.Error("save backup schedule failed", "error", err)
		s.redirectWithError(w, r, target, translate(adminLanguage(r), "auto_save_failed"))
		return
	}
	s.applyHotSettings(saved)
	s.logger.Info("backup schedule changed", "enabled", plan.Enabled, "interval_hours", interval, "keep", keep)
	s.redirect(w, r, target+"?saved=auto-backup", http.StatusSeeOther)
}
