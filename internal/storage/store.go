package storage

import (
	"context"
	"sync"

	"mutag/internal/domain"
)

// TrackEdits serializes file/index changes with the scanner's per-file lookup.
type TrackEdits struct{ trackMu sync.Mutex }

func (e *TrackEdits) LockTrackChanges() func() {
	e.trackMu.Lock()
	return e.trackMu.Unlock
}

type Store interface {
	LockTrackChanges() func()
	TrackAtPath(ctx context.Context, path string) (domain.Track, bool, error)
	Close() error
	Mode() string

	Stats(ctx context.Context) (domain.Stats, error)
	ListTracks(ctx context.Context, q domain.TrackQuery) ([]domain.Track, error)
	GetTrack(ctx context.Context, id string) (domain.Track, error)
	UpsertTrack(ctx context.Context, t domain.Track) error
	RemoveTracks(ctx context.Context, ids []string) error
	ClearTracks(ctx context.Context) error
	ListArtists(ctx context.Context) ([]domain.Artist, error)
	ListAlbums(ctx context.Context) ([]domain.Album, error)

	AddRoot(ctx context.Context, root domain.ScanRoot) (domain.ScanRoot, error)
	ListRoots(ctx context.Context) ([]domain.ScanRoot, error)
	RemoveRoot(ctx context.Context, id string) error
	UpdateRoot(ctx context.Context, root domain.ScanRoot) error

	UpsertJob(ctx context.Context, job domain.Job) error
	ListJobs(ctx context.Context) ([]domain.Job, error)

	UpsertDownload(ctx context.Context, job domain.DownloadJob) error
	ListDownloads(ctx context.Context) ([]domain.DownloadJob, error)

	GetHighlight(ctx context.Context, trackID string) (*domain.Highlight, error)
	SaveHighlight(ctx context.Context, highlight domain.Highlight) error
	RemoveHighlight(ctx context.Context, trackID string) error
}
