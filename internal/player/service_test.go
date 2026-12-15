package player

import (
	"bytes"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"mutag/internal/domain"
	"mutag/internal/storage"
	"mutag/internal/tags"
)

// Use the actual streaming decoder and native writer. A browser preview can't
// reproduce the change in byte offsets when the tag block grows.
func TestWriteDuringPlayback(t *testing.T) {
	for _, ext := range []string{"flac", "mp3", "ogg", "wav", "m4a"} {
		t.Run(ext, func(t *testing.T) {
			ctx := t.Context()
			store := storage.NewMemory()
			editor := tags.New(store, nil)
			if err := editor.EnableNative(); err != nil {
				t.Skip(err)
			}
			dir := t.TempDir()
			path := filepath.Join(dir, "a."+ext)
			if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=14", path).CombinedOutput(); err != nil {
				t.Skip(err, string(out))
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"a", "b"} {
				file := filepath.Join(dir, id+"."+ext)
				if id == "b" {
					if err := os.WriteFile(file, data, 0600); err != nil {
						t.Fatal(err)
					}
				}
				if err := store.UpsertTrack(ctx, domain.Track{ID: id, Path: file, Title: id, Duration: 14}); err != nil {
					t.Fatal(err)
				}
			}
			p := New(store)
			tags.SetWriteGuard(editor, WriteGuard(p))
			defer Reset(p)
			stream := func() *audio.Player {
				p.mu.Lock()
				defer p.mu.Unlock()
				return p.player
			}
			p.SetVolume(ctx, 0)
			p.SetQueue(ctx, []string{"a", "b"}, 0)
			if _, err := p.Play(ctx, "a"); err != nil {
				t.Fatal(err)
			}
			if err := p.Seek(ctx, 3); err != nil {
				t.Fatal(err)
			}
			old := stream()
			before := p.State()
			apply := func(patch domain.TagPatch) {
				t.Helper()
				if _, err := editor.Apply(ctx, patch); err != nil {
					t.Fatal(err)
				}
			}
			apply(domain.TagPatch{TrackID: "a", Fields: map[string]string{"title": "edited"},
				CoverURL: "../../public/afterglow.jpg", Lyrics: "[00:01]first line", Overwrite: true})
			p.onEnd(old) // stale callback after the write
			after := p.State()
			want, err := os.ReadFile("../../public/afterglow.jpg")
			if err != nil {
				t.Fatal(err)
			}
			if info, ok := mygo.NowPlaying.Info(); !ok || !bytes.Equal(info.Artwork, want) {
				t.Fatal("system media controls did not receive the embedded cover")
			}
			if stream() == old || after.TrackID != "a" || after.Title != "edited" || after.QueueIndex != 0 ||
				after.QueueLength != 2 || after.Status != "playing" || after.Volume != 0 || math.Abs(after.Position-before.Position) > 0.5 {
				t.Fatalf("unexpected state after write: %+v -> %+v", before, after)
			}
			current := stream()
			apply(domain.TagPatch{TrackID: "b", Fields: map[string]string{"title": "second"}, Overwrite: true})
			apply(domain.TagPatch{TrackID: "a", Lyrics: "[00:02]external", SidecarOnly: true, WriteSidecar: true})
			if stream() != current {
				t.Fatal("editing another file or only its sidecar interrupted the stream")
			}
			if err := p.Pause(ctx); err != nil {
				t.Fatal(err)
			}
			if err := p.Seek(ctx, 6); err != nil {
				t.Fatal(err)
			}
			apply(domain.TagPatch{TrackID: "a", Fields: map[string]string{"title": "paused edit"}, Overwrite: true})
			if err := editor.Undo(ctx, "a"); err != nil {
				t.Fatal(err)
			}
			if got := p.State(); got.Title != "edited" || got.Status != "paused" || got.TrackID != "a" || math.Abs(got.Position-6) > 0.01 {
				t.Fatalf("paused write and undo: %+v", got)
			}
			if ext == "flac" {
				// Let the new decoder play past the old failure point, then
				// check that a real end still advances exactly once.
				p.Seek(ctx, 11)
				p.Resume(ctx)
				for start := time.Now(); time.Since(start) < 6*time.Second; time.Sleep(25 * time.Millisecond) {
					if got := p.State(); got.TrackID == "b" {
						if info, _ := mygo.NowPlaying.Info(); len(info.Artwork) != 0 {
							t.Fatal("previous track artwork leaked into the next track")
						}
						if time.Since(start) < 2*time.Second || got.QueueIndex != 1 || got.Status != "playing" {
							t.Fatalf("unexpected advance: %+v", got)
						}
						return
					}
				}
				t.Fatalf("did not advance at end: %+v", p.State())
			}
		})
	}
}
