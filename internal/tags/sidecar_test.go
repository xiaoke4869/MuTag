package tags

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"mutag/internal/domain"
	"mutag/internal/filecover"
	"mutag/internal/storage"
)

func sideTest(t *testing.T) (*TagsService, string) {
	t.Helper()
	stem := filepath.Join(t.TempDir(), "song")
	if err := os.WriteFile(stem+".wav", []byte("audio"), 0600); err != nil {
		t.Fatal(err)
	}
	store := storage.NewMemory()
	if err := store.UpsertTrack(context.Background(), domain.Track{ID: "1", Path: stem + ".wav"}); err != nil {
		t.Fatal(err)
	}
	return New(store, nil), stem
}
func TestLRCAloneRenameAndUndo(t *testing.T) {
	ctx := context.Background()
	s, stem := sideTest(t)
	patch := domain.TagPatch{TrackID: "1", SidecarOnly: true, WriteSidecar: true, Lyrics: "[00:00]zero"}
	if _, err := s.Apply(ctx, patch); err == nil {
		t.Fatal("accepted all-zero timeline")
	}
	patch.Lyrics = "[00:01.25]test"
	if _, err := s.Apply(ctx, patch); err != nil {
		t.Fatal(err)
	}
	set, err := s.Read(ctx, "1")
	if err != nil || set.Embedded != "" || set.Sidecar != patch.Lyrics || !set.HasSidecar {
		t.Fatal(set, err)
	}
	if _, err := s.Rename(ctx, "1", "new"); err != nil {
		t.Fatal(err)
	}
	if err := s.Undo(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(stem), "new.lrc")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
func TestSidecarRollbackAndConflicts(t *testing.T) {
	ctx := context.Background()
	s, stem := sideTest(t)
	path := stem + ".lrc"
	write := func(text string) {
		if err := os.WriteFile(path, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(text string) {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != text {
			t.Fatal(string(data), err)
		}
	}
	write("original")
	fake := &testTagger{snapshot: "tag"}
	s.setTagger(fake)
	patch := domain.TagPatch{TrackID: "1", WriteSidecar: true, Lyrics: "[00:02]new"}
	if _, err := s.Apply(ctx, patch); err == nil || fake.writes != 0 {
		t.Fatal("unconfirmed replace")
	}
	patch.ReplaceSidecar = true
	if _, err := s.Apply(ctx, patch); err != nil {
		t.Fatal(err)
	}
	check(patch.Lyrics)
	write("manual")
	if err := s.Undo(ctx, "1"); err == nil || fake.restored != "" {
		t.Fatal("unexpected undo")
	}
	check("manual")
	write(patch.Lyrics)
	if err := s.Undo(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	check("original")
	s.store = rejectUpdate{s.store}
	if _, err := s.Apply(ctx, patch); err == nil {
		t.Fatal("index failure ignored")
	}
	check("original")
}
func TestNativeTimedRoundTrip(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	ctx := context.Background()
	var cover bytes.Buffer
	if err := png.Encode(&cover, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write(cover.Bytes())
	}))
	defer source.Close()
	for _, ext := range []string{"mp3", "flac", "wav", "m4a", "ogg"} {
		t.Run(ext, func(t *testing.T) {
			stem := filepath.Join(t.TempDir(), "song")
			audio := stem + "." + ext
			cmd := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=3", audio)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Skipf("missing codec: %s", out)
			}
			store := storage.NewMemory()
			if err := store.UpsertTrack(ctx, domain.Track{ID: "1", Path: audio}); err != nil {
				t.Fatal(err)
			}
			s := New(store, nil)
			if err := s.EnableNative(); err != nil {
				t.Skip(err)
			}
			iconBefore, err := filecover.Capture(audio)
			if err != nil {
				t.Fatal(err)
			}
			lyrics := "[00:01.00]测试\n[00:02.00]Test"
			if warning, err := s.Apply(ctx, domain.TagPatch{TrackID: "1", Lyrics: lyrics, WriteSidecar: true, Overwrite: true, CoverURL: source.URL}); err != nil || warning != "" {
				t.Fatal(warning, err)
			}
			if runtime.GOOS == "darwin" {
				icon, err := filecover.Capture(audio)
				if err != nil || len(icon.Attributes["com.apple.ResourceFork"]) == 0 {
					t.Fatal("embedded cover did not reach Finder", err)
				}
			}
			entries, err := os.ReadDir(filepath.Dir(audio))
			if err != nil || len(entries) != 2 {
				t.Fatalf("expected only the audio and LRC files, got %v, %v", entries, err)
			}
			got, err := s.Cover(ctx, "1")
			if err != nil || got != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(cover.Bytes()) {
				t.Fatalf("embedded cover differs from download: %v", err)
			}
			read, err := s.Read(ctx, "1")
			if err != nil || !read.HasCover || read.Embedded != lyrics || read.Sidecar != lyrics || read.Duration < 2.8 || read.Duration > 3.2 {
				t.Fatal(read, err)
			}
			if err := s.Undo(ctx, "1"); err != nil {
				t.Fatal(err)
			}
			iconAfter, err := filecover.Capture(audio)
			if err != nil || !reflect.DeepEqual(iconBefore, iconAfter) {
				t.Fatal("undo did not restore the file icon", err)
			}
			read, err = s.Read(ctx, "1")
			if err != nil || read.HasCover || read.Embedded != "" || read.HasSidecar {
				t.Fatal(read, err)
			}
		})
	}
}
