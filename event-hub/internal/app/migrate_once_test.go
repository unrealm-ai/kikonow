package app

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/unrealm-ai/kikoteam/event-hub/internal/testpg"
)

func TestMigrateOnceAppliesAndReleasesWithoutBackend(t *testing.T) {
	dsn, db := testpg.New(t)
	ctx := context.Background()
	cfg := config(dsn)
	files := fstest.MapFS{"000001_probe.sql": {Data: []byte("-- +goose Up\nCREATE TABLE migrate_once_probe(id integer);")}}
	if err := MigrateOnce(ctx, cfg, files, testLogger()); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM goose_db_version WHERE version_id=1 AND is_applied").Scan(&count); err != nil || count != 1 {
		t.Fatalf("migration not applied exactly once: %d %v", count, err)
	}
	if err := MigrateOnce(ctx, cfg, files, testLogger()); err != nil {
		t.Fatalf("second migration could not take the election lock: %v", err)
	}
}
