package library

import (
	"context"

	"mutag/internal/domain"
	"mutag/internal/player"
	"mutag/internal/scan"
	"mutag/internal/storage"
	"mutag/internal/tags"
)

type LibraryService struct {
	store   storage.Store
	scanner *scan.ScanService
	tags    *tags.TagsService
	player  *player.PlayerService
}

func New(store storage.Store, scanner *scan.ScanService, editor *tags.TagsService, playback *player.PlayerService) *LibraryService {
	return &LibraryService{store: store, scanner: scanner, tags: editor, player: playback}
}

func (s *LibraryService) ClearTracks(ctx context.Context) error {
	return scan.WhileIdle(s.scanner, func() error {
		unlock := s.store.LockTrackChanges()
		defer unlock()
		if err := s.store.ClearTracks(ctx); err != nil {
			return err
		}
		tags.ClearUndo(s.tags)
		player.Reset(s.player)
		return nil
	})
}

// RemoveTracks removes tracks from the index while keeping their files intact.
func (s *LibraryService) RemoveTracks(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return scan.WhileIdle(s.scanner, func() error {
		unlock := s.store.LockTrackChanges()
		defer unlock()
		if err := s.store.RemoveTracks(ctx, ids); err != nil {
			return err
		}
		player.RemoveTracks(s.player, ids)
		return nil
	})
}

func (s *LibraryService) Stats(ctx context.Context) (domain.Stats, error) {
	return s.store.Stats(ctx)
}

func (s *LibraryService) ListTracks(ctx context.Context, query domain.TrackQuery) ([]domain.Track, error) {
	return s.store.ListTracks(ctx, query)
}

func (s *LibraryService) GetTrack(ctx context.Context, id string) (domain.Track, error) {
	return s.store.GetTrack(ctx, id)
}

func (s *LibraryService) ListArtists(ctx context.Context) ([]domain.Artist, error) {
	return s.store.ListArtists(ctx)
}

func (s *LibraryService) ListAlbums(ctx context.Context) ([]domain.Album, error) {
	return s.store.ListAlbums(ctx)
}
