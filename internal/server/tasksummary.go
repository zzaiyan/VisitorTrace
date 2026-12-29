package server

import (
	"fmt"
	"strings"

	"github.com/zzaiyan/VisitorTrace/internal/operations"
)

// Multiple selected GeoIP services can share the same warning. The individual
// providers are still identified in the table.
func uniqueWarnings(warnings []string, lang string) []string {
	seen := map[string]bool{}
	out := warnings[:0]
	for _, key := range warnings {
		text := operationWarning(key, lang)
		if !seen[text] {
			out = append(out, key)
			seen[text] = true
		}
	}
	return out
}

// Only render known fields. Legacy summaries may contain long checksums,
// download URLs or provider errors that do not belong in the dashboard.
func taskSummary(t operations.TaskStatus, lang string) string {
	if t.State == "running" {
		return "—"
	}
	if t.State == "failed" {
		msg := strings.ToLower(t.Summary)
		key := "ops_check"
		switch {
		case strings.Contains(msg, "no space") || strings.Contains(msg, "disk is full"):
			key = "ops_space"
		case strings.Contains(msg, "permission") || strings.Contains(msg, "read-only"):
			key = "ops_permission"
		case strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline exceeded"):
			key = "ops_timeout"
		case strings.Contains(msg, "checksum") || strings.Contains(msg, "signature") || strings.Contains(msg, "mismatch"):
			key = "ops_verify"
		}
		return translate(lang, key)
	}
	switch t.Operation {
	case "cleanup":
		var pv, reg, sessions int64
		if n, _ := fmt.Sscanf(t.Summary, "pageviews=%d registrations=%d sessions=%d", &pv, &reg, &sessions); n == 3 {
			return fmt.Sprintf(translate(lang, "ops_removed"), pv, reg, sessions)
		}
	case "auto_backup", "backup":
		return translate(lang, "ops_ready")
	case "self_update":
		if v, ok := strings.CutPrefix(t.Summary, "activated version="); ok && !strings.ContainsAny(v, " /?&") {
			return "v" + v
		}
	default:
		if strings.HasPrefix(t.Operation, "geoip_online_") {
			return translate(lang, "ops_connected")
		}
		if strings.HasPrefix(t.Operation, "geoip_") {
			_, value, ok := strings.Cut(t.Summary, "bytes=")
			var size int64
			if n, _ := fmt.Sscan(value, &size); ok && n == 1 && size > 0 {
				return formatBytes(size)
			}
		}
	}
	return translate(lang, "ops_done")
}
