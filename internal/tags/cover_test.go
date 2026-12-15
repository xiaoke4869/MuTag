package tags

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/netproxy"

	"mutag/internal/domain"
	"mutag/internal/storage"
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
