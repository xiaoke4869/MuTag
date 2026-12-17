package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"mutag/internal/domain"
	"mutag/internal/library"
	"mutag/internal/player"
	"mutag/internal/scan"
	"mutag/internal/storage"
	"mutag/internal/tags"
)

func TestClearAndRescanLibrary(t *testing.T) {
	for _, mode := range []string{"memory", "sqlite"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			dir := t.TempDir()
			var store storage.Store
			if mode == "sqlite" {
				store = openLibrary(dir)
				if store.Mode() != mode {
					store.Close()
					t.Skip("SQLite unavailable")
				}
			} else {
				store = storage.NewMemory()
				seedDemoLibrary(store, dir)
			}
			defer func() { store.Close() }()
			scanner := scan.New(store)
			editor := tags.New(store, nil)
			playback := player.New(store)
			lib := library.New(store, scanner, editor, playback)
			root, err := scanner.AddRoot(ctx, filepath.Join(dir, "demo"))
			if err != nil {
				t.Fatal(err)
			}
			tracks, err := lib.ListTracks(ctx, domain.TrackQuery{})
			if err != nil || len(tracks) == 0 {
				t.Fatal(tracks, err)
			}
			first := tracks[0]
			if err := playback.SetQueue(ctx, []string{first.ID}, 0); err != nil {
				t.Fatal(err)
			}
			if _, err := editor.Apply(ctx, domain.TagPatch{TrackID: first.ID, Fields: map[string]string{"title": "Edited"}, Overwrite: true}); err != nil {
				t.Fatal(err)
			}
			if err := lib.ClearTracks(ctx); err != nil {
				t.Fatal(err)
			}
			if state := playback.State(); state.TrackID != "" || state.QueueLength != 0 || state.Status != "stopped" {
				t.Fatal(state)
			}
			if err := editor.Undo(ctx, first.ID); err == nil {
				t.Fatal("old undo snapshot survived reset")
			}
			if mode == "sqlite" {
				if err := store.Close(); err != nil {
					t.Fatal(err)
				}
				store = openLibrary(dir)
				scanner = scan.New(store)
			}
			if stats, err := store.Stats(ctx); err != nil || stats.Tracks != 0 {
				t.Fatal(stats, err)
			}
			if info, err := os.Stat(first.Path); err != nil || info.Size() != first.Size {
				t.Fatal(info, err)
			}
			done := make(chan string, 1)
			scan.SetEmitter(scanner, func(event domain.ScanEvent) {
				if event.Status != "running" {
					done <- event.Status
				}
			})
			if _, err := scanner.Start(ctx, root.ID); err != nil {
				t.Fatal(err)
			}
			select {
			case status := <-done:
				if status != "done" {
					t.Fatal(status)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("rescan timed out")
			}
			if rescanned, err := store.ListTracks(ctx, domain.TrackQuery{}); err != nil || len(rescanned) != len(tracks) {
				t.Fatal(rescanned, err)
			}
		})
	}
}

func TestRemoveTracksKeepsFilesAndStopsRemovedTrack(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	store := storage.NewMemory()
	path := filepath.Join(dir, "Keep.wav")
	if err := os.WriteFile(path, []byte("audio"), 0600); err != nil {
		t.Fatal(err)
	}
	track := domain.Track{ID: "keep", Path: path, Title: "Keep"}
	if err := store.UpsertTrack(ctx, track); err != nil {
		t.Fatal(err)
	}
	scanner := scan.New(store)
	playback := player.New(store)
	lib := library.New(store, scanner, tags.New(store, nil), playback)
	if err := playback.SetQueue(ctx, []string{track.ID}, 0); err != nil {
		t.Fatal(err)
	}
	if err := lib.RemoveTracks(ctx, []string{track.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetTrack(ctx, track.ID); err == nil {
		t.Fatal("track remained in library")
	}
	if state := playback.State(); state.QueueLength != 0 {
		t.Fatal("removed track remained in playback queue", state)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("audio file was removed", err)
	}
}
