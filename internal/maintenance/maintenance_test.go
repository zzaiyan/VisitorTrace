package maintenance

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/zzaiyan/VisitorTrace/internal/store"
)

func TestIdleCleanupIsQuietButStillUpdatesHealth(t *testing.T) {
	ctx := t.Context()
	db, err := store.Initialize(ctx, filepath.Join(t.TempDir(), "test.db"), "test")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var out bytes.Buffer
	runner := New(db, slog.New(slog.NewJSONHandler(&out, nil)))
	_, _ = runner.RunLogged(ctx)
	statuses, err := db.OperationStatuses(ctx)
	if err != nil || len(statuses) != 1 || statuses[0].Succeeded == nil || !*statuses[0].Succeeded || out.Len() > 0 {
		t.Fatal("idle cleanup", statuses, err, out.String())
	}
}
