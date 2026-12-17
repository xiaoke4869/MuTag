package storage

import (
	"math"
	"path/filepath"
	"testing"

	"mutag/internal/domain"
)

func TestHighlightLifecycle(t *testing.T) {
	for _, mode := range []string{"memory", "sqlite"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			var store Store = NewMemory()
			path := filepath.Join(t.TempDir(), "highlights.db")
			if mode == "sqlite" {
				db, err := OpenSQLite(path)
				if err != nil {
					t.Fatal(err)
				}
				store = db
			}
			t.Cleanup(func() { store.Close() })
			for _, id := range []string{"a", "b"} {
				if err := store.UpsertTrack(ctx, domain.Track{ID: id, Path: "/music/" + id}); err != nil {
					t.Fatal(err)
				}
			}
			for _, h := range []domain.Highlight{{TrackID: "a", Start: 12, End: 30}, {TrackID: "a", Start: 60, End: 90}, {TrackID: "b", Start: 1, End: 10}} {
				if err := store.SaveHighlight(ctx, h); err != nil {
					t.Fatal(err)
				}
			}
			for _, h := range []domain.Highlight{{TrackID: "missing", Start: 0, End: 1}, {TrackID: "a", Start: -1, End: 1}, {TrackID: "a", Start: 1, End: 1}, {TrackID: "a", Start: math.NaN(), End: 1}, {TrackID: "a", Start: 0, End: math.Inf(1)}} {
				if err := store.SaveHighlight(ctx, h); err == nil {
					t.Fatalf("accepted invalid range: %+v", h)
				}
			}
			if err := store.UpsertTrack(ctx, domain.Track{ID: "a", Path: "/music/renamed", Title: "New title"}); err != nil {
				t.Fatal(err)
			}
			if mode == "sqlite" {
				store.Close()
				db, err := OpenSQLite(path)
				if err != nil {
					t.Fatal(err)
				}
				store = db
			}
			if got, err := store.GetHighlight(ctx, "a"); err != nil || got == nil || got.Start != 60 || got.End != 90 {
				t.Fatal("replace/persistence", got, err)
			}
			if err := store.RemoveHighlight(ctx, "a"); err != nil {
				t.Fatal(err)
			}
			if got, err := store.GetHighlight(ctx, "a"); err != nil || got != nil {
				t.Fatal("remove", got, err)
			}
			if err := store.SaveHighlight(ctx, domain.Highlight{TrackID: "a", Start: 0, End: 1}); err != nil {
				t.Fatal(err)
			}
			if err := store.RemoveTracks(ctx, []string{"a"}); err != nil {
				t.Fatal(err)
			}
			if got, err := store.GetHighlight(ctx, "a"); err != nil || got != nil {
				t.Fatal("cascade", got, err)
			}
			if got, err := store.GetHighlight(ctx, "b"); err != nil || got == nil {
				t.Fatal("track isolation", got, err)
			}
			if err := store.ClearTracks(ctx); err != nil {
				t.Fatal(err)
			}
			if got, err := store.GetHighlight(ctx, "b"); err != nil || got != nil {
				t.Fatal("clear cascade", got, err)
			}
		})
	}
}
