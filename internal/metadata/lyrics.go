package metadata

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mutag/internal/domain"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type lyricMatch struct {
	ID           int64   `json:"id"`
	Title        string  `json:"trackName"`
	Artist       string  `json:"artistName"`
	Album        string  `json:"albumName"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	HasSynced    bool    `json:"hasSyncedLyrics"`
	Synced       string  `json:"syncedLyrics"`
	Plain        string  `json:"plainLyrics"`
}

var stamp = regexp.MustCompile(`\[(\d+):([0-5]\d)(?:[.:](\d{1,3}))?\]`)

func Timed(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		rest := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		for strings.HasPrefix(rest, "[") {
			m := stamp.FindStringSubmatch(rest)
			if m == nil || !strings.HasPrefix(rest, m[0]) {
				break
			}
			if strings.Trim(m[1]+m[2]+m[3], "0") != "" {
				return true
			}
			rest = rest[len(m[0]):]
		}
	}
	return false
}
func (m lyricMatch) candidate() domain.LyricCandidate {
	text := m.Synced
	if strings.TrimSpace(text) == "" {
		text = m.Plain
	}
	return domain.LyricCandidate{ID: "lrclib:" + strconv.FormatInt(m.ID, 10), Provider: "lrclib", Title: m.Title, Artist: m.Artist, Album: m.Album, Duration: m.Duration, Text: text, Instrumental: m.Instrumental, Synced: m.HasSynced || Timed(text)}
}
func (s *Service) netLyrics(ctx context.Context, base string, t domain.Track) ([]domain.LyricCandidate, error) {
	list, err := s.netEase(ctx, base, t)
	var out []domain.LyricCandidate
	for _, c := range list {
		out = append(out, domain.LyricCandidate{ID: c.ID, Provider: c.Provider, Title: c.Title, Artist: c.Artist, Album: c.Album, Duration: c.Duration})
	}
	return out, err
}
func (s *Service) Fetch(ctx context.Context, id string) (string, error) {
	provider, key, _ := strings.Cut(id, ":")
	n, err := strconv.ParseInt(key, 10, 64)
	base := s.config(provider)
	if base == "" || err != nil || n <= 0 {
		return "", fmt.Errorf("歌词来源已关闭或编号无效")
	}
	switch provider {
	case "lrclib":
		var m lyricMatch
		if _, err = s.get(ctx, base+"/get/"+key, false, false, &m); err != nil {
			return "", err
		}
		if m.ID != n {
			return "", fmt.Errorf("歌词编号不符")
		}
		return m.candidate().Text, nil
	case "netease":
		var data struct {
			Code int
			LRC  struct{ Lyric string }
		}
		if _, err = s.get(ctx, base+"/song/lyric?id="+key+"&lv=-1&kv=-1&tv=-1", false, false, &data); err != nil {
			return "", err
		}
		if data.Code != 200 {
			return "", fmt.Errorf("网易云歌词不可用 (%d)", data.Code)
		}
		return data.LRC.Lyric, nil
	}
	return "", fmt.Errorf("未知歌词来源")
}
func (s *Service) SearchLyrics(ctx context.Context, t domain.Track, chosen string) domain.LyricSearch {
	list, warnings := collect(ctx, s, t, chosen, func(p source) func(context.Context, string, domain.Track) ([]domain.LyricCandidate, error) {
		return p.lyrics
	})
	for i, c := range list {
		list[i].Review = review(t, c.Title, c.Artist, c.Album, c.Duration)
		list[i].Score = matchScore(t, c.Title, c.Artist, c.Album, c.Duration, list[i].Review)
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if (a.Review == "") != (b.Review == "") {
			return a.Review == ""
		}
		if a.Synced != b.Synced {
			return a.Synced
		}
		return math.Abs(a.Duration-t.Duration) < math.Abs(b.Duration-t.Duration)
	})
	return domain.LyricSearch{Items: list, Warnings: warnings}
}

func (s *Service) lrclib(ctx context.Context, base string, t domain.Track) ([]domain.LyricCandidate, error) {
	q := url.Values{"track_name": {t.Title}}
	if t.Artist != "" {
		q.Set("artist_name", t.Artist)
	}
	rows := []domain.LyricCandidate{}
	seen := map[int64]bool{}
	add := func(m lyricMatch) {
		if m.ID > 0 && !seen[m.ID] {
			seen[m.ID] = true
			rows = append(rows, m.candidate())
		}
	}
	if t.Artist != "" && t.Duration >= 1 && t.Duration <= 3600 {
		args := url.Values{"duration": {strconv.Itoa(int(math.Round(t.Duration)))}}
		if albumName(t.Album) != "" {
			args.Set("album_name", t.Album)
		}
		var m lyricMatch
		status, err := s.get(ctx, base+"/get?"+q.Encode()+"&"+args.Encode(), false, false, &m)
		if err == nil {
			add(m)
		} else if status != 404 {
			return nil, err
		}
	}
	var matches []lyricMatch
	status, err := s.get(ctx, base+"/v2/search?"+q.Encode(), false, false, &matches)
	if status == 404 || status == 405 {
		matches, err = legacy(ctx, s.client, base, q)
	}
	for _, m := range matches {
		add(m)
	}
	return rows, err
}

// Some older instances stream a large array. Keep only complete records.
func legacy(ctx context.Context, client *http.Client, base string, q url.Values) ([]lyricMatch, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(base, "/")+"/search?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "MuTag/0.1.0 (app.mutag.desktop)")
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接 LRCLIB")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("LRCLIB: %s", res.Status)
	}
	dec := json.NewDecoder(io.LimitReader(res.Body, 16<<20))
	if token, err := dec.Token(); err != nil || token != json.Delim('[') {
		return nil, fmt.Errorf("LRCLIB 响应不完整")
	}
	var rows []lyricMatch
	for dec.More() {
		var m lyricMatch
		if err := dec.Decode(&m); err != nil {
			return rows, fmt.Errorf("LRCLIB 响应中断")
		}
		rows = append(rows, m)
	}
	_, err = dec.Token()
	return rows, err
}
func (s *Service) Lyrics(ctx context.Context, title, artist, album string) (string, error) {
	base := s.config("lrclib")
	if base == "" {
		return "", fmt.Errorf("请在设置中启用 LRCLIB")
	}
	return searchLyrics(ctx, s.client, base, title, artist, album)
}
func searchLyrics(ctx context.Context, client *http.Client, base, title, artist, album string) (string, error) {
	q := url.Values{"track_name": {title}}
	if artist != "" {
		q.Set("artist_name", artist)
	}
	rows, err := legacy(ctx, client, base, q)
	best, score := "", 0
	for _, m := range rows {
		if normalize(m.Title) != normalize(title) || (artist != "" && normalize(m.Artist) != normalize(artist)) {
			continue
		}
		c := m.candidate()
		n := 1
		if c.Synced {
			n += 2
		}
		if album != "" && normalize(m.Album) == normalize(album) {
			n++
		}
		if n > score && strings.TrimSpace(c.Text) != "" {
			best, score = c.Text, n
		}
	}
	if best != "" {
		return best, nil
	}
	return "", err
}
