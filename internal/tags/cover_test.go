package tags

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/egoist/mygo/netproxy"

	"mutag/internal/domain"
	"mutag/internal/filecover"
	"mutag/internal/storage"
	tagsnative "mutag/native/tags"
)

func TestCoverDownloadAcrossRedirect(t *testing.T) {
	tagger := NewRustTagger()
	if tagger.client.Transport != netproxy.Transport() {
		t.Fatal("cover downloads must respect the system proxy on redirects")
	}
	data, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAFgAI/ScLttAAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	archive := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(data)
	}))
	defer archive.Close()
	source := httptest.NewServer(http.RedirectHandler(archive.URL+"/image.png", http.StatusTemporaryRedirect))
	defer source.Close()

	path, cleanup, err := tagger.prepareCover(t.Context(), source.URL+"/front-1200")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("saved cover differs from the redirected image: %v", err)
	}
}

func TestCoverSidecar(t *testing.T) {
	ctx := context.Background()
	store := storage.NewMemory()
	stem := filepath.Join(t.TempDir(), "a.b")
	if err := store.UpsertTrack(ctx, domain.Track{ID: "1", Path: stem + ".flac"}); err != nil {
		t.Fatal(err)
	}
	service := New(store, nil)
	if err := os.WriteFile(stem+".cover.jpg", []byte("not an image"), 0600); err != nil {
		t.Fatal(err)
	}
	if url, err := service.Cover(ctx, "1"); err != nil || url != "" {
		t.Fatal(url, err)
	}
	data := []byte("\x89PNG\r\n\x1a\n")
	if err := os.WriteFile(stem+".cover.png", data, 0600); err != nil {
		t.Fatal(err)
	}
	if url, err := service.Cover(ctx, "1"); err != nil || url != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(data) {
		t.Fatal(url, err)
	}
}

// Existing embedded covers also need a file-list icon after a later tag edit.
func TestNativeExistingCoverRefresh(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip(err)
	}
	path := filepath.Join(t.TempDir(), "existing.flac")
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=1", path).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	s := New(storage.NewMemory(), nil)
	if err := s.EnableNative(); err != nil {
		t.Skip(err)
	}
	original, err := os.ReadFile("../../public/afterglow.jpg")
	if err != nil {
		t.Fatal(err)
	}
	cover := filepath.Join(t.TempDir(), "cover.jpg")
	if err := os.WriteFile(cover, original, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := tagsnative.Write(path, tagsnative.Patch{Fields: map[string]string{}, CoverFile: cover, Overwrite: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.store.UpsertTrack(t.Context(), domain.Track{ID: "a", Path: path}); err != nil {
		t.Fatal(err)
	}
	before, err := filecover.Capture(path)
	if err != nil {
		t.Fatal(err)
	}
	warning, err := s.Apply(t.Context(), domain.TagPatch{TrackID: "a", Fields: map[string]string{"title": "edited"}, Overwrite: true})
	if err != nil || warning != "" {
		t.Fatal(warning, err)
	}
	got, err := embeddedArtwork(path)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatal("existing embedded cover changed", err)
	}
	if runtime.GOOS == "darwin" {
		icon, err := filecover.Capture(path)
		if err != nil || len(icon.Attributes["com.apple.ResourceFork"]) == 0 {
			t.Fatal("existing cover not displayed in Finder", err)
		}
	}
	if err := s.Undo(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	after, err := filecover.Capture(path)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("undo changed original icon", err)
	}

	// A fill-empty request must keep and display the actual existing image.
	warning, err = s.Apply(t.Context(), domain.TagPatch{TrackID: "a", CoverURL: "../../resources/icon.png", Overwrite: false})
	if err != nil || warning != "" {
		t.Fatal(warning, err)
	}
	got, err = embeddedArtwork(path)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatal("fill-empty replaced the existing cover", err)
	}
}

// Batch covers must reach the native writer even with no changed text fields.
func TestNativeBatchCoverRewrite(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip(err)
	}
	for _, ext := range []string{"mp3", "flac", "m4a", "wav", "ogg"} {
		t.Run(ext, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "batch."+ext)
			if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=1", path).CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			s := New(storage.NewMemory(), nil)
			if err := s.EnableNative(); err != nil {
				t.Skip(err)
			}
			const lyrics = "[00:01]original lyrics"
			if _, err := tagsnative.Write(path, tagsnative.Patch{
				Fields: map[string]string{"title": "Original"}, Lyrics: lyrics,
				CoverFile: "../../public/afterglow.jpg", Overwrite: true,
			}); err != nil {
				t.Fatal(err)
			}
			original, err := embeddedArtwork(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.store.UpsertTrack(t.Context(), domain.Track{ID: "a", Path: path, Title: "Original"}); err != nil {
				t.Fatal(err)
			}
			before, err := filecover.Capture(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, coverURL := range []string{"", "../../resources/icon.png"} {
				patch := domain.TagPatch{TrackID: "a", RewriteCover: true, CoverURL: coverURL, Overwrite: false}
				warning, err := s.Apply(t.Context(), patch)
				if err != nil || warning != "" {
					t.Fatal("cover-only request failed", warning, err)
				}
				want := original
				if coverURL != "" {
					want, err = os.ReadFile(coverURL)
					if err != nil {
						t.Fatal(err)
					}
				}
				got, err := embeddedArtwork(path)
				if err != nil || !bytes.Equal(got, want) {
					t.Fatal("batch artwork was not written", err)
				}
				set, err := s.Read(t.Context(), "a")
				if err != nil || set.Title != "Original" || set.Embedded != lyrics {
					t.Fatal("batch artwork changed text or lyrics", set, err)
				}
				if runtime.GOOS == "darwin" {
					icon, err := filecover.Capture(path)
					if err != nil || len(icon.Attributes["com.apple.ResourceFork"]) == 0 {
						t.Fatal("batch cover did not refresh Finder icon", err)
					}
				}
				if err := s.Undo(t.Context(), "a"); err != nil {
					t.Fatal(err)
				}
				got, err = embeddedArtwork(path)
				if err != nil || !bytes.Equal(got, original) {
					t.Fatal("undo did not restore original artwork", err)
				}
				after, err := filecover.Capture(path)
				if err != nil || !reflect.DeepEqual(before, after) {
					t.Fatal("undo did not restore original file icon", err)
				}
			}
		})
	}
}
