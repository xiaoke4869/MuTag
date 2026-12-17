package storage

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"

	"mutag/internal/domain"
)

type Memory struct {
	TrackEdits
	mu         sync.RWMutex
	tracks     map[string]domain.Track
	trackIDs   []string
	roots      map[string]domain.ScanRoot
	rootIDs    []string
	jobs       map[string]domain.Job
	downloads  map[string]domain.DownloadJob
	highlights map[string]domain.Highlight
}

func NewMemory() *Memory {
	return &Memory{
		tracks:     map[string]domain.Track{},
		roots:      map[string]domain.ScanRoot{},
		jobs:       map[string]domain.Job{},
		downloads:  map[string]domain.DownloadJob{},
		highlights: map[string]domain.Highlight{},
	}
}

func (m *Memory) Close() error { return nil }
func (m *Memory) Mode() string { return "memory" }

func (m *Memory) Stats(ctx context.Context) (domain.Stats, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	artists := map[string]struct{}{}
	albums := map[string]struct{}{}
	missing := 0
	last := ""
	for _, t := range m.tracks {
		if t.Artist != "" {
			artists[t.Artist] = struct{}{}
		}
		if t.Album != "" {
			albums[t.Album+"\x00"+t.AlbumArtist] = struct{}{}
		}
		if t.Status == "missing" {
			missing++
		}
		if t.UpdatedAt > last {
			last = t.UpdatedAt
		}
	}
	for _, r := range m.roots {
		if r.LastScan > last {
			last = r.LastScan
		}
	}
	return domain.Stats{
		Tracks:   len(m.tracks),
		Artists:  len(artists),
		Albums:   len(albums),
		Missing:  missing,
		LastScan: last,
	}, nil
}

func (m *Memory) ListTracks(ctx context.Context, q domain.TrackQuery) ([]domain.Track, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	search := strings.ToLower(strings.TrimSpace(q.Search))
	out := make([]domain.Track, 0, len(m.trackIDs))
	for _, id := range m.trackIDs {
		t := m.tracks[id]
		if q.Artist != "" && !strings.EqualFold(t.Artist, q.Artist) {
			continue
		}
		if q.Album != "" && !strings.EqualFold(t.Album, q.Album) {
			continue
		}
		if search != "" {
			hay := strings.ToLower(t.Title + " " + t.Artist + " " + t.Album + " " + t.Path)
			if !strings.Contains(hay, search) {
				continue
			}
		}
		out = append(out, t)
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Artist != b.Artist {
			return a.Artist < b.Artist
		}
		if a.Album != b.Album {
			return a.Album < b.Album
		}
		if a.DiscNo != b.DiscNo {
			return a.DiscNo < b.DiscNo
		}
		if a.TrackNo != b.TrackNo {
			return a.TrackNo < b.TrackNo
		}
		return a.Title < b.Title
	})

	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	if offset >= len(out) {
		return []domain.Track{}, nil
	}
	out = out[offset:]
	limit := q.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > len(out) {
		limit = len(out)
	}
	return out[:limit], nil
}

func (m *Memory) ClearTracks(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.tracks)
	clear(m.highlights)
	m.trackIDs = nil
	return nil
}

func (m *Memory) RemoveTracks(ctx context.Context, ids []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	remove := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		remove[id] = struct{}{}
		delete(m.tracks, id)
	}
	for id := range m.highlights {
		if _, ok := remove[id]; ok {
			delete(m.highlights, id)
		}
	}
	kept := m.trackIDs[:0]
	for _, id := range m.trackIDs {
		if _, ok := remove[id]; !ok {
			kept = append(kept, id)
		}
	}
	m.trackIDs = kept
	return nil
}

func (m *Memory) GetTrack(ctx context.Context, id string) (domain.Track, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	t, ok := m.tracks[id]
	if !ok {
		return domain.Track{}, fmt.Errorf("track %q not found", id)
	}
	return t, nil
}

func (m *Memory) UpsertTrack(ctx context.Context, t domain.Track) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.tracks[t.ID]; !exists {
		m.trackIDs = append(m.trackIDs, t.ID)
	}
	m.tracks[t.ID] = t
	return nil
}

func (m *Memory) ListArtists(ctx context.Context) ([]domain.Artist, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	type agg struct {
		tracks int
		albums map[string]struct{}
	}
	byName := map[string]*agg{}
	for _, t := range m.tracks {
		if t.Artist == "" {
			continue
		}
		a := byName[t.Artist]
		if a == nil {
			a = &agg{albums: map[string]struct{}{}}
			byName[t.Artist] = a
		}
		a.tracks++
		if t.Album != "" {
			a.albums[t.Album] = struct{}{}
		}
	}
	out := make([]domain.Artist, 0, len(byName))
	for name, a := range byName {
		out = append(out, domain.Artist{Name: name, TrackCount: a.tracks, AlbumCount: len(a.albums)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (m *Memory) ListAlbums(ctx context.Context) ([]domain.Album, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	type agg struct {
		title  string
		artist string
		year   int
		tracks int
		cover  string
	}
	byKey := map[string]*agg{}
	for _, t := range m.tracks {
		if t.Album == "" {
			continue
		}
		key := t.Album + "\x00" + t.AlbumArtist
		a := byKey[key]
		if a == nil {
			a = &agg{title: t.Album, artist: t.AlbumArtist, year: t.Year}
			byKey[key] = a
		}
		a.tracks++
		if a.year == 0 || (t.Year != 0 && t.Year < a.year) {
			a.year = t.Year
		}
		if a.cover == "" {
			a.cover = t.CoverURL
		}
	}
	out := make([]domain.Album, 0, len(byKey))
	for _, a := range byKey {
		out = append(out, domain.Album{Title: a.title, Artist: a.artist, Year: a.year, TrackCount: a.tracks, CoverURL: a.cover})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out, nil
}

func (m *Memory) AddRoot(ctx context.Context, root domain.ScanRoot) (domain.ScanRoot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, exists := m.roots[root.ID]; exists {
		return existing, nil
	}
	m.rootIDs = append(m.rootIDs, root.ID)
	m.roots[root.ID] = root
	return root, nil
}

func (m *Memory) ListRoots(ctx context.Context) ([]domain.ScanRoot, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.ScanRoot, 0, len(m.rootIDs))
	for _, id := range m.rootIDs {
		out = append(out, m.roots[id])
	}
	return out, nil
}

func (m *Memory) RemoveRoot(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.roots, id)
	if i := slices.Index(m.rootIDs, id); i >= 0 {
		m.rootIDs = slices.Delete(m.rootIDs, i, i+1)
	}
	return nil
}

func (m *Memory) UpdateRoot(ctx context.Context, root domain.ScanRoot) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.roots[root.ID] = root
	return nil
}

func (m *Memory) UpsertJob(ctx context.Context, job domain.Job) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.jobs[job.ID] = job
	return nil
}

func (m *Memory) ListJobs(ctx context.Context) ([]domain.Job, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.Job, 0, len(m.jobs))
	for _, j := range m.jobs {
		out = append(out, j)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out, nil
}

func (m *Memory) UpsertDownload(ctx context.Context, job domain.DownloadJob) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.downloads[job.ID] = job
	return nil
}

func (m *Memory) ListDownloads(ctx context.Context) ([]domain.DownloadJob, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.DownloadJob, 0, len(m.downloads))
	for _, j := range m.downloads {
		out = append(out, j)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out, nil
}

func (m *Memory) GetHighlight(ctx context.Context, trackID string) (*domain.Highlight, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	h, ok := m.highlights[trackID]
	if !ok {
		return nil, nil
	}
	return &h, nil
}
func (m *Memory) SaveHighlight(ctx context.Context, h domain.Highlight) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.tracks[h.TrackID]; !ok {
		return fmt.Errorf("track %q not found", h.TrackID)
	}
	if err := validateHighlight(h); err != nil {
		return err
	}
	m.highlights[h.TrackID] = h
	return nil
}
func (m *Memory) RemoveHighlight(ctx context.Context, trackID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.highlights, trackID)
	return nil
}

func (m *Memory) TrackAtPath(ctx context.Context, path string) (domain.Track, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, t := range m.tracks {
		if t.Path == path {
			return t, true, nil
		}
	}
	return domain.Track{}, false, nil
}
