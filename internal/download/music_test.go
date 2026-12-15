package download

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mutag/internal/domain"
	"mutag/internal/storage"
)

func waitForSong(t *testing.T, s *DownloadService, id string, timeout time.Duration) domain.DownloadJob {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		jobs, err := s.List(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, job := range jobs {
			if job.ID == id && job.Status != "pending" && job.Status != "downloading" {
				return job
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	_ = s.Cancel(context.Background(), id)
	t.Fatal("timeout waiting for song")
	return domain.DownloadJob{}
}

func TestLiveMusic(t *testing.T) {
	if os.Getenv("MUTAG_TEST_MUSIC") != "1" {
		t.Skip("opt-in network test")
	}
	ctx := context.Background()
	dir := t.TempDir()
	s := New(storage.NewMemory(), func() string { return dir })
	results, err := s.Search(ctx, "Kevin MacLeod Carefree", 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, song := range results.Songs {
		if song.Title != "Carefree" || song.Artist != "Kevin MacLeod" {
			continue
		}
		job, err := s.AddSong(ctx, song)
		if err != nil {
			t.Fatal(err)
		}
		job = waitForSong(t, s, job.ID, 90*time.Second)
		if job.Status != "done" || filepath.Base(job.Output) != "Carefree - Kevin MacLeod.flac" || job.DoneBytes < 1024 {
			t.Fatalf("%+v", job)
		}
		t.Logf("%s, %d bytes, %s", song.Quality, job.DoneBytes, filepath.Base(job.Output))
		return
	}
	t.Fatal("missing test song")
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(body string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body))}
}

func TestMusicSearchAndDownload(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "音乐")
	s := New(storage.NewMemory(), func() string { return dir })
	var bad atomic.Bool
	bad.Store(true)
	s.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "media.kuwo.cn" {
			if bad.Load() {
				return response("<html>expired</html>"), nil
			}
			return response("fLaC0123456789"), nil
		}
		if r.Method != "POST" || r.PostFormValue("platform") != "kuwo" {
			t.Error("wrong platform or method")
		}
		switch r.URL.Query().Get("act") {
		case "search":
			if r.PostFormValue("keyword") != "海 & 风" || r.PostFormValue("page") != "2" || r.PostFormValue("size") != "20" {
				t.Error(r.PostForm)
			}
			return response(`{"code":0,"data":{"total":"43","has_more":true,"list":[
				{"id":"123","name":"海/风","artist":"A:B","duration":"170","album_name":"山","minfo":[{"format":"mp3","bitrate":"320"},{"format":"flac","bitrate":"2000"}]},
				{"id":456,"duration":80,"minfo":[{"format":"mp3","bitrate":"128"},{"format":"mp3","bitrate":320},{"format":"mp3","bitrate":"96"}]},
				{"id":789,"minfo":[]}]}}`), nil
		case "song":
			if r.PostFormValue("id") != "123" {
				t.Error(r.PostForm)
			}
			return response(`{"code":0,"data":{"list":[{"id":123,"name":"changed","time":45,"sign":"abc","minfo":[{"format":"mp3","bitrate":320},{"format":"flac","bitrate":"2000"},{"format":"mp3","bitrate":"128"}]}]}}`), nil
		case "getUrl":
			if r.PostFormValue("songid") != "123" || r.PostFormValue("format") != "flac" || r.PostFormValue("bitrate") != "2000" || r.PostFormValue("sign") != "abc" || r.PostFormValue("time") != "45" {
				t.Error(r.PostForm)
			}
			return response(`{"code":0,"data":{"url":"https://media.kuwo.cn/opaque?token=secret"}}`), nil
		}
		t.Error("unexpected request")
		return response(""), nil
	})
	page, err := s.Search(ctx, " 海 & 风 ", 2)
	if err != nil || page.Total != 43 || !page.HasMore || len(page.Songs) != 3 {
		t.Fatal(page, err)
	}
	if page.Songs[0].Quality != "FLAC" || page.Songs[0].Duration != 170 || page.Songs[1].Quality != "MP3 320K" || page.Songs[2].Quality != "" {
		t.Fatal(page)
	}
	job, err := s.AddSong(ctx, page.Songs[0])
	if err != nil {
		t.Fatal(err)
	}
	first := waitForSong(t, s, job.ID, 3*time.Second)
	if first.Status != "failed" || first.Output != "" {
		t.Fatal(first)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	bad.Store(false)
	original := filepath.Join(dir, "海_风 - A_B.flac")
	if err := os.WriteFile(original, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	if err := s.Resume(ctx, job.ID); err != nil {
		t.Fatal(err)
	}
	finished := waitForSong(t, s, job.ID, 3*time.Second)
	if finished.Status != "done" || finished.Name != "海/风 - A:B" || finished.Quality != "FLAC" || finished.Output != filepath.Join(job.Directory, "海_风 - A_B-2.flac") || strings.Contains(finished.URL, "secret") {
		t.Fatal(finished)
	}
	if b, _ := os.ReadFile(original); string(b) != "old" {
		t.Fatal("overwritten")
	}
	if b, _ := os.ReadFile(finished.Output); string(b) != "fLaC0123456789" {
		t.Fatal("incomplete")
	}
}

func TestMusicErrors(t *testing.T) {
	s := New(storage.NewMemory(), t.TempDir)
	for _, body := range []string{`{"code":1,"msg":"unavailable","data":[]}`, "<html>", "{}"} {
		s.client.Transport = transport(func(*http.Request) (*http.Response, error) { return response(body), nil })
		if _, err := s.Search(context.Background(), "test", 1); err == nil {
			t.Error(body)
		}
	}
}
