package tags

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"

	"mutag/internal/domain"
	"mutag/internal/filecover"
	"mutag/internal/files"
	"mutag/internal/metadata"
	"mutag/internal/storage"
)

// Tagger is the seam for the Rust/lofty native module.
type Tagger interface {
	Read(ctx context.Context, ref files.Ref) (domain.TagSet, error)
	Write(ctx context.Context, ref files.Ref, patch domain.TagPatch) error
	Snapshot(ctx context.Context, ref files.Ref) (string, error)
	Restore(ctx context.Context, ref files.Ref, snapshot string) error
}

type NoopTagger struct{}

func (NoopTagger) Read(ctx context.Context, ref files.Ref) (domain.TagSet, error) {
	return domain.TagSet{Path: ref.DisplayPath()}, nil
}

func (NoopTagger) Write(ctx context.Context, ref files.Ref, patch domain.TagPatch) error {
	return fmt.Errorf("原生标签写入模块尚未接入")
}

func (NoopTagger) Snapshot(ctx context.Context, ref files.Ref) (string, error) {
	return "", fmt.Errorf("原生标签快照模块尚未接入")
}

func (NoopTagger) Restore(ctx context.Context, ref files.Ref, snapshot string) error {
	return fmt.Errorf("原生标签快照模块尚未接入")
}

type tagSnapshot struct {
	icon           *filecover.Snapshot
	previousSource string
	sides          []sideChange
	track          domain.Track
	file           string
}

type TagsService struct {
	store        storage.Store
	metadata     *metadata.Service
	tagger       Tagger
	snapshots    map[string]tagSnapshot
	beforeWrite  func(domain.Track) func()
	lyricSources map[string]string
	onLyrics     func(string)
}

// OnLyrics installs a nonblocking listener before playback starts.
func OnLyrics(s *TagsService, fn func(string)) { s.onLyrics = fn }

// PlaybackLyrics reads both copies and the last explicit write target atomically.
func PlaybackLyrics(ctx context.Context, s *TagsService, id string) (domain.TagSet, string, error) {
	unlock := s.store.LockTrackChanges()
	defer unlock()
	if err := ctx.Err(); err != nil {
		return domain.TagSet{}, "", err
	}
	set, err := s.Read(ctx, id)
	return set, s.lyricSources[id], err
}

// SetWriteGuard coordinates in-place audio file changes with the player.
// The returned function runs after commit or rollback, including on undo.
func SetWriteGuard(s *TagsService, guard func(domain.Track) func()) {
	s.beforeWrite = guard
}

func New(store storage.Store, meta *metadata.Service) *TagsService {
	return &TagsService{
		store:        store,
		metadata:     meta,
		tagger:       NoopTagger{},
		snapshots:    make(map[string]tagSnapshot),
		lyricSources: make(map[string]string),
	}
}

func (s *TagsService) setTagger(t Tagger) {
	if t != nil {
		s.tagger = t
	}
}

func (s *TagsService) Read(ctx context.Context, trackID string) (domain.TagSet, error) {
	track, err := s.store.GetTrack(ctx, trackID)
	if err != nil {
		return domain.TagSet{}, err
	}
	set := domain.TagSet{
		Duration: track.Duration, Title: track.Title, Artist: track.Artist, AlbumArtist: track.AlbumArtist,
		Album: track.Album, TrackNo: track.TrackNo, DiscNo: track.DiscNo,
		Year: track.Year, Genre: track.Genre, Path: track.Path, Format: track.Format,
	}
	if track.Path == "" {
		return set, nil
	}
	if read, err := s.tagger.Read(ctx, files.NewPathRef(track.Path)); err == nil {
		if read.Duration > 0 {
			set.Duration = read.Duration
		}
		if read.Title != "" {
			set.Title = read.Title
		}
		if read.Artist != "" {
			set.Artist = read.Artist
		}
		if read.Album != "" {
			set.Album = read.Album
		}
		if read.AlbumArtist != "" {
			set.AlbumArtist = read.AlbumArtist
		}
		if read.Genre != "" {
			set.Genre = read.Genre
		}
		if read.Year > 0 {
			set.Year = read.Year
		}
		if read.TrackNo > 0 {
			set.TrackNo = read.TrackNo
		}
		if read.DiscNo > 0 {
			set.DiscNo = read.DiscNo
		}
		set.HasCover, set.Comment, set.Lyrics = read.HasCover, read.Comment, read.Lyrics
	}
	set.Embedded = set.Lyrics
	path := strings.TrimSuffix(track.Path, filepath.Ext(track.Path)) + ".lrc"
	if info, err := os.Lstat(path); err == nil {
		set.HasSidecar = true
		if info.Mode().IsRegular() && info.Size() <= 8<<20 {
			if data, err := os.ReadFile(path); err == nil {
				if !utf8.Valid(data) {
					data, _ = simplifiedchinese.GB18030.NewDecoder().Bytes(data)
				}
				set.Sidecar = strings.TrimPrefix(string(data), "\ufeff")
				if set.Lyrics == "" {
					set.Lyrics = set.Sidecar
				}
			}
		}
	}
	return set, nil
}

func Reader(s *TagsService) Tagger { return s.tagger }

func (s *TagsService) Lyrics(ctx context.Context, title, artist, album string) (string, error) {
	return s.metadata.Lyrics(ctx, title, artist, album)
}

func (s *TagsService) query(ctx context.Context, id, title, artist, album string) (domain.Track, error) {
	t, err := s.store.GetTrack(ctx, id)
	if err != nil {
		return t, err
	}
	if t.Duration <= 0 && t.Path != "" {
		if set, err := s.tagger.Read(ctx, files.NewPathRef(t.Path)); err == nil {
			t.Duration = set.Duration
		}
	}
	t.Title, t.Artist, t.Album = strings.TrimSpace(title), strings.TrimSpace(artist), strings.TrimSpace(album)
	if t.Title == "" {
		return t, fmt.Errorf("请先填写标题")
	}
	return t, nil
}
func (s *TagsService) SearchTags(ctx context.Context, id, title, artist, album, source string) (domain.TagSearch, error) {
	t, err := s.query(ctx, id, title, artist, album)
	if err != nil {
		return domain.TagSearch{}, err
	}
	return s.metadata.Search(ctx, t, source), nil
}
func (s *TagsService) Release(ctx context.Context, id, title, artist, album, candidateID string) (domain.TagCandidate, error) {
	t, err := s.query(ctx, id, title, artist, album)
	if err != nil {
		return domain.TagCandidate{}, err
	}
	return s.metadata.Resolve(ctx, t, candidateID)
}
func (s *TagsService) SearchLyrics(ctx context.Context, id, title, artist, album, source string) (domain.LyricSearch, error) {
	t, err := s.query(ctx, id, title, artist, album)
	if err != nil {
		return domain.LyricSearch{}, err
	}
	return s.metadata.SearchLyrics(ctx, t, source), nil
}
func (s *TagsService) FetchLyrics(ctx context.Context, id string) (string, error) {
	return s.metadata.Fetch(ctx, id)
}

// Apply snapshots native tags before writing, then updates the library.
// If no native engine is loaded, basic fields can be stored in the index only.
func (s *TagsService) Apply(ctx context.Context, patch domain.TagPatch) (string, error) {
	unlock := s.store.LockTrackChanges()
	defer unlock()
	track, err := s.store.GetTrack(ctx, patch.TrackID)
	if err != nil {
		return "", err
	}

	_, offline := s.tagger.(NoopTagger)
	indexOnly := offline || track.Path == ""
	if len(patch.Lyrics) > 8<<20 {
		return "", fmt.Errorf("歌词文件超过 8 MB")
	}
	if patch.SidecarOnly && !patch.WriteSidecar {
		return "", fmt.Errorf("请选择歌词写入位置")
	}
	if (patch.Lyrics != "" && !patch.SidecarOnly || patch.CoverURL != "" || patch.RewriteCover || patch.Fields["comment"] != "") && indexOnly {
		return "", fmt.Errorf("原生标签模块不可用，无法保存歌词、注释或封面")
	}
	if track.Status == "missing" {
		return "", fmt.Errorf("文件缺失，请先恢复文件并重新扫描")
	}
	ref := files.NewPathRef(track.Path)
	before := tagSnapshot{track: track, previousSource: s.lyricSources[track.ID]}
	var iconWarning string
	_, nativeTagger := s.tagger.(*RustTagger)
	hasLyrics := patch.Lyrics != ""
	var lrc sideChange
	var lyrics []byte
	if patch.WriteSidecar {
		if info, err := os.Stat(track.Path); err != nil || !info.Mode().IsRegular() {
			return "", fmt.Errorf("找不到音乐文件")
		}
		lyrics = []byte(patch.Lyrics)
		lrc, err = prepareSide(track.Path, ".lrc", lyrics, patch.ReplaceSidecar)
		if err != nil {
			return "", err
		}
		if patch.SidecarOnly {
			patch.Lyrics = ""
		}
		patch.WriteSidecar = false
	}
	nativeWrite := !indexOnly && (len(patch.Fields) > 0 || patch.Lyrics != "" || patch.CoverURL != "" || patch.RewriteCover)
	if nativeWrite {
		before.file, err = s.tagger.Snapshot(ctx, ref)
		if err != nil {
			return "", fmt.Errorf("无法创建标签快照，已取消写入: %w", err)
		}
		if before.file == "" {
			return "", fmt.Errorf("标签快照为空，已取消写入")
		}
		if nativeTagger {
			read, _ := s.tagger.Read(ctx, ref)
			if patch.CoverURL != "" || read.HasCover {
				before.icon, err = filecover.Capture(track.Path)
				if err != nil {
					iconWarning = "歌曲已保存，但无法保存原文件图标，未更新文件列表封面"
				}
			}
		}
	}

	for key, value := range patch.Fields {
		value = strings.TrimSpace(value)
		if value == "" && !patch.Overwrite {
			continue
		}
		patch.Fields[key] = value
		if key == "trackNo" || key == "discNo" || key == "year" {
			if value == "" {
				value = "0"
			} else if n, err := strconv.Atoi(value); err != nil || n < 1 || n > 9999 {
				return "", fmt.Errorf("年份、音轨号与碟号应为 1 至 9999 的整数")
			}
		}
		switch key {
		case "title":
			track.Title = value
		case "artist":
			track.Artist = value
		case "album":
			track.Album = value
		case "albumArtist":
			track.AlbumArtist = value
		case "genre":
			track.Genre = value
		case "year":
			if n, err := strconv.Atoi(value); err == nil {
				track.Year = n
			}
		case "trackNo":
			if n, err := strconv.Atoi(value); err == nil {
				track.TrackNo = n
			}
		case "discNo":
			if n, err := strconv.Atoi(value); err == nil {
				track.DiscNo = n
			}
		}
	}
	track.MatchScore = 1
	track.Status = "ok"
	if track.Title == "" || track.Artist == "" || track.Album == "" || track.Album == "未整理" {
		track.Status = "untagged"
		track.MatchScore = 0
	}
	track.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	rollback := func(cause error) (string, error) {
		sideErr := before.restoreSides()
		var fileErr error
		if nativeWrite {
			fileErr = s.tagger.Restore(context.WithoutCancel(ctx), ref, before.file)
		}
		if sideErr != nil || fileErr != nil {
			s.snapshots[track.ID] = before
		}
		return "", errors.Join(cause, sideErr, fileErr)
	}
	if nativeWrite {
		// Finish any network request before taking the player lock.
		if native, ok := s.tagger.(*RustTagger); ok && strings.TrimSpace(patch.CoverURL) != "" {
			path, cleanup, err := native.prepareCover(ctx, patch.CoverURL)
			if err != nil {
				return "", fmt.Errorf("无法准备封面，已取消写入: %w", err)
			}
			defer cleanup()
			patch.CoverURL = path
		}
		if s.beforeWrite != nil {
			defer s.beforeWrite(before.track)()
		}
		if err := s.tagger.Write(ctx, ref, patch); err != nil {
			return rollback(fmt.Errorf("文件写入失败，曲库未更新: %w", err))
		}
	}
	if lyrics != nil {
		if err := lrc.apply(track.Path, lyrics); err != nil {
			return rollback(err)
		}
		before.sides = []sideChange{lrc}
	}
	if err := s.store.UpsertTrack(ctx, track); err != nil {
		return rollback(err)
	}
	if before.icon != nil {
		// Read the saved cover so fill-empty writes cannot display a skipped candidate.
		data, err := embeddedArtwork(track.Path)
		if err == nil {
			err = filecover.Sync(track.Path, data)
		}
		if err != nil {
			restoreErr := filecover.Restore(track.Path, before.icon)
			iconWarning = fmt.Sprintf("封面已写入音频文件，文件列表封面更新失败: %v", errors.Join(err, restoreErr))
		}
	}
	s.snapshots[track.ID] = before
	if hasLyrics {
		s.lyricSources[track.ID] = "embedded"
		if patch.SidecarOnly {
			s.lyricSources[track.ID] = "sidecar"
		}
		if s.onLyrics != nil {
			s.onLyrics(track.ID)
		}
	}
	if indexOnly && len(patch.Fields) > 0 {
		return "仅更新曲库索引，未写入本地文件", nil
	}
	return iconWarning, nil
}

// ClearUndo requires the caller to hold the store's track change lock.
func ClearUndo(s *TagsService) { clear(s.snapshots); clear(s.lyricSources) }

func (s *TagsService) Undo(ctx context.Context, trackID string) error {
	unlock := s.store.LockTrackChanges()
	defer unlock()
	before, ok := s.snapshots[trackID]
	if !ok {
		return fmt.Errorf("没有可撤销的标签快照")
	}
	if err := before.restoreSides(); err != nil {
		s.snapshots[trackID] = before
		return err
	}
	s.snapshots[trackID] = before
	if before.file != "" {
		if s.beforeWrite != nil {
			defer s.beforeWrite(before.track)()
		}
		if err := s.tagger.Restore(ctx, files.NewPathRef(before.track.Path), before.file); err != nil {
			return err
		}
	}
	if err := filecover.Restore(before.track.Path, before.icon); err != nil {
		return fmt.Errorf("标签已恢复，文件图标恢复失败: %w", err)
	}
	// A file may not have had tags before the edit. Keep filename-derived
	// titles, index-only fields and the original completeness status intact.
	if err := s.store.UpsertTrack(ctx, before.track); err != nil {
		return err
	}
	delete(s.snapshots, trackID)
	if before.previousSource == "" {
		delete(s.lyricSources, trackID)
	} else {
		s.lyricSources[trackID] = before.previousSource
	}
	if s.onLyrics != nil {
		s.onLyrics(trackID)
	}
	return nil
}
