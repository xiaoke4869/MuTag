package metadata

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"mutag/internal/settings"
)

type lyricTransport func(req *http.Request) (*http.Response, error)

func (f lyricTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestLyricsSelectsCompleteText(t *testing.T) {
	lrc := "[ti:海 & 风]\r\n[00:00.12]第一行\r\n\r\n[05:00.88]最后一行\r\n"
	matches := []lyricMatch{
		{Title: "海 & 风", Artist: "不同歌手", Synced: "wrong"},
		{Title: "海 & 风", Artist: "A+B", Album: "夜", Plain: "plain"},
		{Title: "海 & 风", Artist: "A+B", Synced: "alternate"},
		{Title: "海 & 风", Artist: "A+B", Album: "夜", Synced: lrc},
	}
	for _, tc := range []struct {
		length int
		want   string
	}{{4, lrc}, {2, "plain"}, {1, ""}} {
		client := &http.Client{Transport: lyricTransport(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path != "/api/search" || req.URL.Query().Get("track_name") != "海 & 风" || req.URL.Query().Get("artist_name") != "A+B" {
				t.Fatal(req.URL)
			}
			data, _ := json.Marshal(matches[:tc.length])
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
		})}
		text, err := searchLyrics(context.Background(), client, "https://example.test/api/", "海 & 风", "A+B", "夜")
		if err != nil || text != tc.want {
			t.Fatalf("%q %v", text, err)
		}
	}
}

func TestDisabledLyricsProvider(t *testing.T) {
	set := settings.New(t.TempDir())
	next := set.Get()
	next.Providers = nil
	if err := set.Save(next); err != nil {
		t.Fatal(err)
	}
	if _, err := New(set).Lyrics(context.Background(), "title", "", ""); err == nil {
		t.Fatal("disabled provider contacted")
	}
}

func TestLyricsReturnsWholeRecordsDuringInterruptedResponse(t *testing.T) {
	for _, tc := range []struct {
		body string
		fail bool
	}{
		{`[{"trackName":"A","artistName":"B","syncedLyrics":"[00:01]ok"}, {"trackName":`, false},
		{`[{"trackName":"A","artistName":"B","syncedLyrics":"[00:01]partial`, true},
	} {
		client := &http.Client{Transport: lyricTransport(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		lyrics, err := searchLyrics(context.Background(), client, "https://example.test/api", "A", "B", "C")
		if (err != nil) != tc.fail || (!tc.fail && lyrics != "[00:01]ok") {
			t.Fatal(lyrics, err)
		}
	}
}

func TestLiveLyrics(t *testing.T) {
	if os.Getenv("MUTAG_TEST_LRCLIB") != "1" {
		t.Skip("opt-in network test")
	}
	text, err := New(settings.New(t.TempDir())).Lyrics(context.Background(), "Hello", "Adele", "25")
	if err != nil || !strings.Contains(text, "[00:") || !strings.Contains(text, "\n") {
		t.Fatal("no synced lyrics", err)
	}
	t.Logf("received %d lines", strings.Count(text, "\n")+1)
}
