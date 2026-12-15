package storage

import (
	"context"
	"path/filepath"
	"testing"

	"mutag/internal/domain"
)

func TestDownloadHistory(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "history.db")
	db, err := OpenSQLite(path)
	if err != nil {
		t.Skipf("native SQLite unavailable: %v", err)
	}
	want := domain.DownloadJob{ID: "123", Name: "海 - 林", Directory: "/tmp/音乐", Kind: "music", URL: "https://example.org/123", Status: "paused", Quality: "FLAC"}
	if err := db.UpsertDownload(ctx, want); err != nil {
		t.Fatal(err)
	}
	want.Status = "done"
	want.Output = "/tmp/音乐/海 - 林.flac"
	if err := db.UpsertDownload(ctx, want); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	got, err := db.ListDownloads(ctx)
	if err != nil || len(got) != 1 || got[0] != want {
		t.Fatal(got, err)
	}
}
