package download

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mutag/internal/storage"
)

func TestPauseAndResume(t *testing.T) {
	dir := t.TempDir()
	requestCtx, cancel := context.WithCancel(context.Background())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "bytes=3-" {
			w.Header().Set("Content-Range", "bytes 3-5/6")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte("def"))
			return
		}
		w.Header().Set("Content-Length", "6")
		_, _ = w.Write([]byte("abc"))
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-requestCtx.Done():
		}
	}))
	defer server.Close()
	defer cancel()
	ctx := context.Background()
	s := New(storage.NewMemory(), func() string { return dir })
	job, err := s.Add(ctx, server.URL+"/song.wav")
	if err != nil {
		t.Fatal(err)
	}
	wait := func(ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for !ready() {
			if time.Now().After(deadline) {
				t.Fatal("timed out waiting for download")
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	wait(func() bool {
		info, err := os.Stat(filepath.Join(dir, "."+hashURL(job.URL)+".part"))
		return err == nil && info.Size() == 3
	})
	if err := s.Pause(ctx, job.ID); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { jobs, _ := s.List(ctx); return jobs[0].Status == "paused" })
	if err := s.Resume(ctx, job.ID); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { jobs, _ := s.List(ctx); return len(jobs) == 1 && jobs[0].Status == "done" })
	result, err := os.ReadFile(filepath.Join(dir, "song.wav"))
	if err != nil || string(result) != "abcdef" {
		t.Fatal(string(result), err)
	}
}
