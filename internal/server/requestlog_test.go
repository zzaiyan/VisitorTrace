package server

import (
	"github.com/zzaiyan/VisitorTrace/internal/operations"
	"strings"
	"testing"
	"time"
)

func TestRequestLogDeduplication(t *testing.T) {
	var f requestFailures
	at := time.Now()
	if ok, _ := f.admit("write", "A", "busy", at); !ok {
		t.Fatal("first error missing")
	}
	for i := 0; i < 10; i++ {
		if ok, _ := f.admit("write", "A", "busy", at.Add(time.Second)); ok {
			t.Fatal("duplicate emitted")
		}
	}
	if ok, n := f.admit("write", "A", "busy", at.Add(time.Minute)); !ok || n != 10 {
		t.Fatal(ok, n)
	}
	if ok, _ := f.admit("write", "B", "busy", at.Add(time.Minute)); !ok {
		t.Fatal("different site suppressed")
	}
	if ok, _ := f.admit("write", "B", "interrupted", at.Add(time.Minute)); !ok {
		t.Fatal("different cause suppressed")
	}
}
func TestTaskSummaryFilters(t *testing.T) {
	for _, lang := range []string{"zh-CN", "en", "ja"} {
		tasks := []operations.TaskStatus{
			{Operation: "geoip_update", State: "success", Summary: "source=https://example.org?token=secret sha256=secret bytes=2100"},
			{Operation: "backup", State: "success", Summary: "archive=secret sha256=secret"},
			{Operation: "auto_backup", State: "failed", Summary: "error=permission denied secret"},
		}
		for _, item := range tasks {
			if got := taskSummary(item, lang); got == "" || strings.Contains(got, "secret") {
				t.Fatal(got)
			}
		}
		if n := len(uniqueWarnings([]string{"geoip_online_x_failed", "geoip_online_y_failed", "backup_missing"}, lang)); n != 2 {
			t.Fatal(n)
		}
	}
}
