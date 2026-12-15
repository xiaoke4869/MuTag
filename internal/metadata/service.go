package metadata

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/width"
	"mutag/internal/domain"
	"mutag/internal/settings"
)

type source struct {
	id     string
	tags   func(context.Context, string, domain.Track) ([]domain.TagCandidate, error)
	lyrics func(context.Context, string, domain.Track) ([]domain.LyricCandidate, error)
}
type cached struct {
	body  []byte
	until time.Time
}
type Service struct {
	settings *settings.SettingsService
	client   *http.Client
	sources  []source
	mu       sync.Mutex
	cache    map[string]cached
	pending  map[string]chan struct{}
	next     time.Time
}

func New(set *settings.SettingsService) *Service {
	s := &Service{settings: set, client: &http.Client{Timeout: 14 * time.Second}, cache: make(map[string]cached), pending: make(map[string]chan struct{})}
	s.sources = []source{{"musicbrainz", s.musicBrainz, nil}, {"lrclib", nil, s.lrclib}, {"netease", s.netEase, s.netLyrics}}
	return s
}

func (s *Service) config(id string) string {
	for _, p := range s.settings.Get().Providers {
		if p.Enabled && p.ID == id {
			return strings.TrimRight(p.BaseURL, "/")
		}
	}
	return ""
}

// Cache successful catalog requests only. Never cache lyric bodies or errors.
func (s *Service) get(ctx context.Context, endpoint string, mb, cache bool, dest any) (int, error) {
	if cache {
		for {
			s.mu.Lock()
			if c, ok := s.cache[endpoint]; ok && time.Now().Before(c.until) {
				s.mu.Unlock()
				return 200, json.Unmarshal(c.body, dest)
			}
			ch, ok := s.pending[endpoint]
			if !ok {
				s.pending[endpoint] = make(chan struct{})
				s.mu.Unlock()
				break
			}
			s.mu.Unlock()
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-ch:
			}
		}
		defer func() { s.mu.Lock(); close(s.pending[endpoint]); delete(s.pending, endpoint); s.mu.Unlock() }()
	}
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "MuTag/0.1.0 (app.mutag.desktop)")
	req.Header.Set("Accept", "application/json")
	var res *http.Response
	for attempt := 0; ; attempt++ {
		if mb {
			s.mu.Lock()
			start := time.Now()
			if s.next.After(start) {
				start = s.next
			}
			s.next = start.Add(time.Second)
			s.mu.Unlock()
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-time.After(time.Until(start)):
			}
		}
		res, err = s.client.Do(req)
		if err != nil {
			return 0, fmt.Errorf("连接失败或超时")
		}
		if attempt > 0 || (res.StatusCode != 429 && res.StatusCode != 503) {
			break
		}
		delay := 2 * time.Second
		if header := res.Header.Get("Retry-After"); header != "" {
			if n, parseErr := strconv.Atoi(header); parseErr == nil && n >= 0 && n <= 10 {
				delay = time.Duration(n) * time.Second
			} else {
				break
			}
		}
		res.Body.Close()
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(delay):
		}
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return res.StatusCode, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	const limit = 16 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(body) > limit || json.Unmarshal(body, dest) != nil {
		return 200, fmt.Errorf("响应不完整或格式异常")
	}
	if cache && len(body) <= 1<<20 {
		s.mu.Lock()
		if len(s.cache) >= 64 {
			for k := range s.cache {
				delete(s.cache, k)
				break
			}
		}
		s.cache[endpoint] = cached{body, time.Now().Add(15 * time.Minute)}
		s.mu.Unlock()
	}
	return 200, nil
}

type results[T any] struct {
	items   []T
	warning string
}

func collect[T any](ctx context.Context, s *Service, t domain.Track, chosen string, pick func(source) func(context.Context, string, domain.Track) ([]T, error)) ([]T, []string) {
	var jobs []chan results[T]
	for _, src := range s.sources {
		fn, base := pick(src), s.config(src.id)
		if fn == nil || base == "" || (chosen != "" && chosen != src.id) {
			continue
		}
		job := make(chan results[T], 1)
		jobs = append(jobs, job)
		go func() {
			c, cancel := context.WithTimeout(ctx, 24*time.Second)
			defer cancel()
			rows, err := fn(c, base, t)
			r := results[T]{items: rows}
			if err != nil {
				r.warning = src.id + " · " + err.Error()
			}
			job <- r
		}()
	}
	items := []T{}
	warnings := []string{}
	if len(jobs) == 0 {
		warnings = append(warnings, "请先在设置中启用可用来源")
	}
	for _, job := range jobs {
		r := <-job
		items = append(items, r.items...)
		if r.warning != "" {
			warnings = append(warnings, r.warning)
		}
	}
	return items, warnings
}
func normalize(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(width.Fold.String(s)), " "))
}
func albumName(s string) string {
	if s == "未整理" {
		return ""
	}
	return s
}

var version = regexp.MustCompile(`(?i)\blive\b|演唱会|演唱會|现场|現場|翻唱|伴奏|\bremix\b|\binstrumental\b|\bremaster(?:ed)?\b|重制|重製`)

func flags(v string) string { return strings.ToLower(version.FindString(v)) }
func review(t domain.Track, title, artist, album string, d float64) string {
	switch {
	case normalize(title) != normalize(t.Title):
		return "标题或版本不同"
	case t.Artist == "" || normalize(t.Artist) != normalize(artist):
		return "歌手待核对"
	case flags(t.Title+" "+t.Album) != flags(title+" "+album):
		return "版本标记不同"
	case d <= 0 || t.Duration <= 0:
		return "时长未知"
	case math.Abs(t.Duration-d) > 2:
		return fmt.Sprintf("时长相差 %.1f 秒", math.Abs(t.Duration-d))
	case albumName(t.Album) != "" && normalize(album) != normalize(t.Album):
		return "专辑不符"
	}
	return ""
}
func rank(t domain.Track, c *domain.TagCandidate) {
	c.Review = review(t, c.Title, c.Artist, c.Album, c.Duration)
	if c.Review == "" && c.Album == "" {
		c.Review = "缺少发行信息"
	}
	c.Score = matchScore(t, c.Title, c.Artist, c.Album, c.Duration, c.Review)
}

func matchScore(t domain.Track, title, artist, album string, duration float64, warning string) float64 {
	score := 0.0
	if normalize(title) == normalize(t.Title) {
		score += .40
	}
	if t.Artist != "" && normalize(artist) == normalize(t.Artist) {
		score += .30
	}
	if duration > 0 && t.Duration > 0 && math.Abs(duration-t.Duration) <= 2 {
		score += .24
	}
	if album != "" && normalize(album) == normalize(t.Album) {
		score += .06
	}
	if warning != "" {
		score = math.Min(.89, score)
	}
	return math.Round(score*100) / 100
}

func (s *Service) Search(ctx context.Context, t domain.Track, chosen string) domain.TagSearch {
	list, warnings := collect(ctx, s, t, chosen, func(p source) func(context.Context, string, domain.Track) ([]domain.TagCandidate, error) {
		return p.tags
	})
	for i := range list {
		rank(t, &list[i])
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Score > list[j].Score })
	out := []domain.TagCandidate{}
	seen := map[string]bool{}
	for _, c := range list {
		if seen[c.ID] {
			continue
		}
		seen[c.ID] = true
		c.Fields = fieldsFor(t, c)
		out = append(out, c)
	}
	if len(out) > 1 && out[0].Review == "" && out[0].Score == out[1].Score {
		for i := range out {
			if out[i].Score == out[0].Score {
				out[i].Review = "多个版本同分，请手动选择"
			}
		}
	}
	return domain.TagSearch{Items: out, Warnings: warnings}
}

func fieldsFor(track domain.Track, c domain.TagCandidate) []domain.TagField {
	if track.Album == "未整理" {
		track.Album = ""
	}
	values := []struct {
		key, label, current, proposed string
	}{
		{"title", "标题", track.Title, c.Title},
		{"artist", "艺术家", track.Artist, c.Artist},
		{"album", "专辑", track.Album, c.Album},
		{"albumArtist", "专辑艺术家", track.AlbumArtist, c.AlbumArtist},
		{"year", "年份", intString(track.Year), intString(c.Year)},
		{"trackNo", "音轨号", intString(track.TrackNo), intString(c.TrackNo)},
		{"discNo", "碟号", intString(track.DiscNo), intString(c.DiscNo)},
	}
	out := make([]domain.TagField, 0, len(values))
	for _, v := range values {
		out = append(out, domain.TagField{
			Key: v.key, Label: v.label, Current: v.current, Proposed: v.proposed,
			Source: c.Provider, Confidence: c.Score,
		})
	}
	return out
}

func intString(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func escapeQuery(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}
