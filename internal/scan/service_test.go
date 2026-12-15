package scan

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"mutag/internal/domain"
	"mutag/internal/files"
	"mutag/internal/storage"
	"mutag/internal/tags"
)

func TestScanPreservesReviewedFieldsAndHandlesCancellation(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "01 - Demo - First.wav")
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	store := storage.NewMemory()
	scan := New(store)
	root, err := scan.AddRoot(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	job := domain.Job{ID: "scan", Type: "scan"}
	scan.run(ctx, root, job)
	track, err := store.GetTrack(ctx, hashString(path))
	if err != nil {
		t.Fatal(err)
	}
	track.Title, track.Album, track.Status = "Edited", "My Album", "ok"
	if err := store.UpsertTrack(ctx, track); err != nil {
		t.Fatal(err)
	}
	scan.run(ctx, root, job)
	next, _ := store.GetTrack(ctx, track.ID)
	if track != next {
		t.Fatal("rescan discarded changes", next)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	scan.run(canceled, root, job)
	jobs, _ := store.ListJobs(ctx)
	if len(jobs) != 1 || jobs[0].Status != "canceled" {
		t.Fatal(jobs)
	}
}

func TestRenameRescanAndReuseOldPath(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "Artist - Song.mp3")
	add := func() {
		if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	add()
	store := storage.NewMemory()
	scan := New(store)
	root, err := scan.AddRoot(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	job := domain.Job{ID: "scan", Type: "scan"}
	scan.run(ctx, root, job)
	id := hashString(path)
	next, err := tags.New(store, nil).Rename(ctx, id, "Song-Artist")
	if err != nil {
		t.Fatal(err)
	}
	scan.run(ctx, root, job)
	tracks, _ := store.ListTracks(ctx, domain.TrackQuery{})
	if len(tracks) != 1 || tracks[0].ID != id || tracks[0].Path != next {
		t.Fatal(tracks)
	}
	add()
	scan.run(ctx, root, job)
	tracks, _ = store.ListTracks(ctx, domain.TrackQuery{})
	first, _ := store.GetTrack(ctx, id)
	if len(tracks) != 2 || first.Path != next || first.Title != "Song" {
		t.Fatal(tracks)
	}
}

func TestRemoveRootKeepsMusic(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.wav")
	if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	store := storage.NewMemory()
	service := New(store)
	root, err := service.AddRoot(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	service.run(ctx, root, domain.Job{ID: "test"})
	if err = service.RemoveRoot(ctx, root.ID); err != nil {
		t.Fatal(err)
	}
	if roots, err := service.ListRoots(ctx); err != nil || len(roots) != 0 {
		t.Fatal(roots, err)
	}
	if _, err := store.GetTrack(ctx, hashString(path)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

type durationReader struct{}

func (durationReader) Read(context.Context, files.Ref) (domain.TagSet, error) {
	return domain.TagSet{Title: "Embedded", Duration: 270.1}, nil
}
func TestBackfillDuration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(path, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	store := storage.NewMemory()
	s := New(store)
	if err := store.UpsertTrack(ctx, domain.Track{ID: "1", Title: "Reviewed", Path: path, Size: 4}); err != nil {
		t.Fatal(err)
	}
	SetReader(s, durationReader{})
	if err := s.indexFile(ctx, path); err != nil {
		t.Fatal(err)
	}
	item, err := store.GetTrack(ctx, "1")
	if err != nil || item.Title != "Reviewed" || item.Duration != 270.1 {
		t.Fatal(item, err)
	}
}
