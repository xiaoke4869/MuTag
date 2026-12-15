package metadata

import (
	"context"
	"fmt"
	"mutag/internal/domain"
	"mutag/internal/settings"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func fixture(t *testing.T, h http.HandlerFunc, enabled ...string) *Service {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	set := settings.New(t.TempDir())
	cfg := set.Get()
	for i, p := range cfg.Providers {
		cfg.Providers[i].Enabled = false
		cfg.Providers[i].BaseURL = server.URL + "/" + p.ID
		for _, id := range enabled {
			if id == p.ID {
				cfg.Providers[i].Enabled = true
			}
		}
	}
	if err := set.Save(cfg); err != nil {
		t.Fatal(err)
	}
	return New(set)
}

func TestReleasesAndCache(t *testing.T) {
	var calls atomic.Int32
	s := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/musicbrainz/recording":
			fmt.Fprint(w, `{"recordings":[{"id":"a","title":"晴天","length":269740,"artist-credit":[{"name":"周杰伦"}],"releases":[{"id":"live","title":"演唱会"},{"id":"b","title":"叶惠美","date":"2003-07-29"}]},{"id":"c","title":"晴天","length":299000,"artist-credit":[{"name":"周杰伦"}],"releases":[{"id":"d","title":"叶惠美"}]}]}`)
		case "/musicbrainz/release/b":
			calls.Add(1)
			fmt.Fprint(w, `{"id":"b","artist-credit":[{"name":"多人"}],"media":[{"position":2,"tracks":[{"position":4,"recording":{"id":"a"}}]}]}`)
		default:
			t.Errorf("unexpected %s", r.URL)
			w.WriteHeader(400)
		}
	}, "musicbrainz", "coverart")
	track := domain.Track{Title: "晴天", Artist: "周杰伦", Album: "叶惠美", Duration: 270}
	for range 2 {
		res := s.Search(context.Background(), track, "")
		if len(res.Items) != 3 || len(res.Warnings) != 0 {
			t.Fatal(res)
		}
		c := res.Items[0]
		if c.Year != 2003 || c.AlbumArtist != "多人" || c.ReleaseID != "b" || c.DiscNo != 2 || c.TrackNo != 4 || c.Score != 1 || c.Review != "" || !strings.Contains(c.CoverURL, "/b/front-1200") {
			t.Fatal(c)
		}
		for _, other := range res.Items[1:] {
			if other.Review == "" {
				t.Fatal(other)
			}
		}
	}
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
}

func TestIndependentSources(t *testing.T) {
	s := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/musicbrainz/recording":
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(503)
		case "/netease/search/get/web":
			fmt.Fprint(w, `{"code":200,"result":{"songs":[{"id":17,"name":"Rain","artists":[{"name":"X"}],"duration":270000,"album":{"id":2,"name":"A"}}]}}`)
		case "/netease/song/detail/":
			fmt.Fprint(w, `{"code":200,"songs":[{"id":17,"album":{"picUrl":"https://example.test/cover"}}]}`)
		case "/netease/song/lyric":
			fmt.Fprint(w, `{"code":200,"lrc":{"lyric":"[00:01]test"}}`)
		default:
			t.Errorf("unexpected %s", r.URL)
			w.WriteHeader(400)
		}
	}, "netease", "musicbrainz")
	ctx := context.Background()
	track := domain.Track{Title: "Rain", Artist: "X", Duration: 270}
	r := s.Search(ctx, track, "")
	if len(r.Warnings) != 1 || len(r.Items) != 1 || r.Items[0].ID != "netease:17" || r.Items[0].CoverURL == "" {
		t.Fatal(r)
	}
	cfg := s.settings.Get()
	for i, p := range cfg.Providers {
		cfg.Providers[i].Enabled = p.ID == "netease"
	}
	if err := s.settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if r = s.Search(ctx, track, ""); len(r.Warnings) != 0 || len(r.Items) != 1 {
		t.Fatal(r)
	}
	lyrics := s.SearchLyrics(ctx, track, "")
	if len(lyrics.Items) != 1 || lyrics.Items[0].Review != "" {
		t.Fatal(lyrics)
	}
	if text, err := s.Fetch(ctx, lyrics.Items[0].ID); err != nil || !Timed(text) {
		t.Fatal(err)
	}
	if _, err := s.Fetch(ctx, "lrclib:17"); err == nil {
		t.Fatal("disabled source")
	}
}

func TestLyricsVersions(t *testing.T) {
	s := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/lrclib/get":
			if r.URL.Query().Get("duration") != "270" || r.URL.Query().Get("album_name") != "" {
				t.Error(r.URL)
			}
			fmt.Fprint(w, `{"id":31,"trackName":"A","artistName":"B","duration":299,"syncedLyrics":"[00:01]live"}`)
		case "/lrclib/v2/search":
			fmt.Fprint(w, `[{"id":31,"trackName":"A","artistName":"B","duration":299},{"id":32,"trackName":"A","artistName":"B","duration":270,"hasSyncedLyrics":true}]`)
		case "/lrclib/get/32":
			fmt.Fprint(w, `{"id":32,"syncedLyrics":"[00:00][01:00]test"}`)
		default:
			t.Errorf("unexpected %s", r.URL)
		}
	}, "lrclib")
	ctx := context.Background()
	res := s.SearchLyrics(ctx, domain.Track{Title: "A", Artist: "B", Album: "未整理", Duration: 269.75}, "")
	if len(res.Items) != 2 || res.Items[0].ID != "lrclib:32" || res.Items[0].Score != .94 || res.Items[1].Score != .7 || res.Items[1].Review == "" {
		t.Fatal(res)
	}
	text, err := s.Fetch(ctx, "lrclib:32")
	if err != nil || !Timed(text) || Timed("[00:00.00]a\n[00:00]b") || Timed("[00:62]a") {
		t.Fatal(err)
	}
}

func TestLiveSources(t *testing.T) {
	if os.Getenv("MUTAG_TEST_SOURCES") != "1" {
		t.Skip("opt-in network test")
	}
	set := settings.New(t.TempDir())
	cfg := set.Get()
	for i := range cfg.Providers {
		cfg.Providers[i].Enabled = true
	}
	if err := set.Save(cfg); err != nil {
		t.Fatal(err)
	}
	s := New(set)
	for _, id := range []string{"netease", "musicbrainz", "lrclib"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			track := domain.Track{Title: "十年", Artist: "陈奕迅", Duration: 205}
			if id == "lrclib" {
				res := s.SearchLyrics(ctx, domain.Track{Title: "Hello", Artist: "Adele", Album: "25", Duration: 295}, id)
				if len(res.Items) == 0 {
					t.Fatal(res.Warnings)
				}
				t.Log("versions", len(res.Items), res.Warnings)
				return
			}
			res := s.Search(ctx, track, id)
			if len(res.Items) == 0 {
				t.Fatal(res.Warnings)
			}
			t.Log("candidates", len(res.Items), res.Items[0].ID, res.Items[0].Title, res.Items[0].Duration, res.Warnings)
			if id == "netease" {
				text, err := s.Fetch(ctx, res.Items[0].ID)
				if err != nil || !Timed(text) {
					t.Fatal("lyrics", err)
				}
			}
		})
	}
}
