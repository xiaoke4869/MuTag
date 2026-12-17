package tags

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"mutag/internal/domain"
	"mutag/internal/files"
	"mutag/internal/storage"
)

type testTagger struct {
	NoopTagger
	snapshot   string
	writes     int
	restored   string
	writeError error
}

func (f *testTagger) Snapshot(context.Context, files.Ref) (string, error) {
	if f.snapshot == "" {
		return "", errors.New("snapshot unavailable")
	}
	return f.snapshot, nil
}
func (f *testTagger) Write(context.Context, files.Ref, domain.TagPatch) error {
	f.writes++
	return f.writeError
}
func (f *testTagger) Restore(_ context.Context, _ files.Ref, value string) error {
	f.restored = value
	return nil
}

func TestReviewedPatchAndUndo(t *testing.T) {
	for _, mode := range []string{"native", "no-snapshot", "index-only"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			store := storage.NewMemory()
			original := domain.Track{ID: "1", Path: "sample.wav", Title: "Original", Artist: "Artist", Status: "untagged"}
			if err := store.UpsertTrack(ctx, original); err != nil {
				t.Fatal(err)
			}
			service := New(store, nil)
			fake := &testTagger{}
			if mode == "native" {
				fake.snapshot = "before"
			}
			if mode != "index-only" {
				service.setTagger(fake)
			}
			warning, err := service.Apply(ctx, domain.TagPatch{TrackID: "1", Fields: map[string]string{"album": "New"}})
			after, _ := store.GetTrack(ctx, "1")
			if mode == "no-snapshot" {
				if err == nil || fake.writes != 0 || original != after {
					t.Fatal("failed snapshot must leave index and file alone")
				}
				return
			}
			if err != nil || after.Title != original.Title || after.Album != "New" {
				t.Fatal(after, err)
			}
			if (mode == "index-only") != (warning != "") {
				t.Fatal("unexpected write warning", warning)
			}
			if err := service.Undo(ctx, "1"); err != nil {
				t.Fatal(err)
			}
			restored, _ := store.GetTrack(ctx, "1")
			if restored != original || fake.restored != fake.snapshot {
				t.Fatal("incomplete undo", restored)
			}
			if err := service.Undo(ctx, "1"); err == nil {
				t.Fatal("snapshot applied twice")
			}
		})
	}
}

func TestCoverOnlyRewriteRequiresNativeWriter(t *testing.T) {
	store := storage.NewMemory()
	original := domain.Track{ID: "1", Path: "sample.flac", Title: "Original"}
	if err := store.UpsertTrack(t.Context(), original); err != nil {
		t.Fatal(err)
	}
	s := New(store, nil)
	patch := domain.TagPatch{TrackID: "1", RewriteCover: true}
	if _, err := s.Apply(t.Context(), patch); err == nil {
		t.Fatal("index-only mode must not report a successful cover rewrite")
	}
	after, _ := store.GetTrack(t.Context(), "1")
	if after != original {
		t.Fatal("rejected cover rewrite changed the index")
	}
	fake := &testTagger{snapshot: "before"}
	s.setTagger(fake)
	if warning, err := s.Apply(t.Context(), patch); err != nil || warning != "" || fake.writes != 1 {
		t.Fatal("cover-only rewrite did not reach the writer", warning, err, fake.writes)
	}
	if err := s.Undo(t.Context(), "1"); err != nil || fake.restored != "before" {
		t.Fatal("cover-only rewrite cannot be undone", err)
	}
}

type rejectUpdate struct{ storage.Store }

func (rejectUpdate) UpsertTrack(context.Context, domain.Track) error {
	return errors.New("index unavailable")
}

func TestRenameSidecarsConflictsAndRollback(t *testing.T) {
	ctx := context.Background()
	base := filepath.Join(t.TempDir(), "Original")
	next := filepath.Join(filepath.Dir(base), "标题-艺术家")
	store := storage.NewMemory()
	if err := store.UpsertTrack(ctx, domain.Track{ID: "track", Path: base + ".FLAC", Title: "Original"}); err != nil {
		t.Fatal(err)
	}
	suffixes := []string{".FLAC", ".lrc", ".cover.jpg"}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(path, body string) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil || string(data) != body {
			t.Fatal(path, err, string(data))
		}
	}
	for _, suffix := range suffixes {
		write(base+suffix, suffix)
	}
	service := New(store, nil)
	for _, stem := range []string{"", "   ", "..", "../escape", "a/b", "a\\b", "a\x00b"} {
		if _, err := service.Rename(ctx, "track", stem); err == nil {
			t.Fatal(stem)
		}
	}
	for _, suffix := range suffixes {
		write(next+suffix, "existing")
		if _, err := service.Rename(ctx, "track", "标题-艺术家"); err == nil {
			t.Fatal("overwrote existing file")
		}
		check(next+suffix, "existing")
		if err := os.Remove(next + suffix); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := New(rejectUpdate{store}, nil).Rename(ctx, "track", "标题-艺术家"); err == nil {
		t.Fatal("index failure ignored")
	}
	for _, suffix := range suffixes {
		check(base+suffix, suffix)
	}
	if _, err := service.Apply(ctx, domain.TagPatch{TrackID: "track", Fields: map[string]string{"title": "Edited"}, Overwrite: true}); err != nil {
		t.Fatal(err)
	}
	if path, err := service.Rename(ctx, "track", "标题-艺术家"); err != nil || path != next+".FLAC" {
		t.Fatal(path, err)
	}
	for _, suffix := range suffixes {
		check(next+suffix, suffix)
	}
	if err := service.Undo(ctx, "track"); err != nil {
		t.Fatal(err)
	}
	set, err := service.Read(ctx, "track")
	if err != nil || set.Path != next+".FLAC" || set.Title != "Original" || set.Lyrics != ".lrc" {
		t.Fatal(set, err)
	}
}

func TestApplyFailureDoesNotPublishNewTags(t *testing.T) {
	ctx := context.Background()
	store := storage.NewMemory()
	t0 := domain.Track{ID: "1", Path: "test.wav", Title: "original"}
	if err := store.UpsertTrack(ctx, t0); err != nil {
		t.Fatal(err)
	}
	for _, backend := range []storage.Store{store, rejectUpdate{store}} {
		service := New(backend, nil)
		fake := &testTagger{snapshot: "original"}
		if backend == store {
			fake.writeError = errors.New("read only")
		}
		service.setTagger(fake)
		_, err := service.Apply(ctx, domain.TagPatch{TrackID: t0.ID, Fields: map[string]string{"title": "new"}, Overwrite: true})
		after, _ := store.GetTrack(ctx, t0.ID)
		if err == nil || after != t0 || fake.writes != 1 || (backend != store && fake.restored != "original") {
			t.Fatal(after, err, fake)
		}
	}
}
