package storage

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"

	"mutag/internal/domain"
)

type SQLite struct {
	TrackEdits
	db *sqlite.DB
}

func OpenSQLite(path string) (*SQLite, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{BusyTimeout: 5 * time.Second})
	if err != nil {
		return nil, err
	}
	s := &SQLite{db: db}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *SQLite) Close() error { return s.db.Close() }
func (s *SQLite) Mode() string { return "sqlite" }

func (s *SQLite) migrate(ctx context.Context) error {
	stmts := []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA foreign_keys=ON`,
		`CREATE TABLE IF NOT EXISTS tracks (
			id TEXT PRIMARY KEY,
			title TEXT NOT NULL DEFAULT '',
			artist TEXT NOT NULL DEFAULT '',
			album_artist TEXT NOT NULL DEFAULT '',
			album TEXT NOT NULL DEFAULT '',
			track_no INTEGER NOT NULL DEFAULT 0,
			disc_no INTEGER NOT NULL DEFAULT 0,
			year INTEGER NOT NULL DEFAULT 0,
			genre TEXT NOT NULL DEFAULT '',
			duration REAL NOT NULL DEFAULT 0,
			path TEXT NOT NULL DEFAULT '',
			format TEXT NOT NULL DEFAULT '',
			bitrate INTEGER NOT NULL DEFAULT 0,
			sample_rate INTEGER NOT NULL DEFAULT 0,
			size INTEGER NOT NULL DEFAULT 0,
			cover_url TEXT NOT NULL DEFAULT '',
			match_score REAL NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'untagged',
			updated_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS tracks_artist ON tracks(artist)`,
		`CREATE INDEX IF NOT EXISTS tracks_album ON tracks(album)`,
		`CREATE INDEX IF NOT EXISTS tracks_path ON tracks(path)`,
		`CREATE TABLE IF NOT EXISTS highlights (
   track_id TEXT PRIMARY KEY REFERENCES tracks(id) ON DELETE CASCADE,
   start REAL NOT NULL CHECK(start >= 0),
   end REAL NOT NULL CHECK(end > start)
  )`,
		`CREATE TABLE IF NOT EXISTS roots (
			id TEXT PRIMARY KEY,
			path TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT 'folder',
			file_count INTEGER NOT NULL DEFAULT 0,
			last_scan TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'idle'
		)`,
		`CREATE TABLE IF NOT EXISTS jobs (
			id TEXT PRIMARY KEY,
			type TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT '',
			message TEXT NOT NULL DEFAULT '',
			progress REAL NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS downloads (
			id TEXT PRIMARY KEY,
			url TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT '',
			output TEXT NOT NULL DEFAULT '',
			error TEXT NOT NULL DEFAULT '',
			progress REAL NOT NULL DEFAULT 0,
			total_bytes INTEGER NOT NULL DEFAULT 0,
			done_bytes INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT ''
		)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Execute(ctx, stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	// Existing download history predates song names and per-job destinations.
	columns, err := s.db.Query(ctx, "PRAGMA table_info(downloads)")
	if err != nil {
		return err
	}
	existing := make(map[string]bool)
	for _, row := range columns.Values {
		existing[asString(row[1])] = true
	}
	for _, column := range []string{"name", "directory", "quality"} {
		if !existing[column] {
			if _, err := s.db.Execute(ctx, "ALTER TABLE downloads ADD COLUMN "+column+" TEXT NOT NULL DEFAULT ''"); err != nil {
				return fmt.Errorf("migrate downloads: %w", err)
			}
		}
	}
	return nil
}

const trackColumns = `id, title, artist, album_artist, album, track_no, disc_no, year, genre, duration, path, format, bitrate, sample_rate, size, cover_url, match_score, status, updated_at`

func (s *SQLite) Stats(ctx context.Context) (domain.Stats, error) {
	var stats domain.Stats
	queries := []struct {
		sql string
		dst *int
	}{
		{`SELECT COUNT(*) FROM tracks`, &stats.Tracks},
		{`SELECT COUNT(DISTINCT artist) FROM tracks WHERE artist <> ''`, &stats.Artists},
		{`SELECT COUNT(*) FROM (SELECT DISTINCT album, album_artist FROM tracks WHERE album <> '')`, &stats.Albums},
		{`SELECT COUNT(*) FROM tracks WHERE status = 'missing'`, &stats.Missing},
	}
	for _, q := range queries {
		rows, err := s.db.Query(ctx, q.sql)
		if err != nil {
			return stats, err
		}
		if len(rows.Values) > 0 && len(rows.Values[0]) > 0 {
			*q.dst = int(asInt64(rows.Values[0][0]))
		}
	}
	rows, err := s.db.Query(ctx, `SELECT COALESCE(MAX(last_scan), '') FROM roots`)
	if err != nil {
		return stats, err
	}
	if len(rows.Values) > 0 && len(rows.Values[0]) > 0 {
		stats.LastScan = asString(rows.Values[0][0])
	}
	return stats, nil
}

func (s *SQLite) ListTracks(ctx context.Context, q domain.TrackQuery) ([]domain.Track, error) {
	var where []string
	var args []any
	if q.Search != "" {
		like := "%" + q.Search + "%"
		where = append(where, `(title LIKE ? OR artist LIKE ? OR album LIKE ? OR path LIKE ?)`)
		args = append(args, like, like, like, like)
	}
	if q.Artist != "" {
		where = append(where, `artist = ?`)
		args = append(args, q.Artist)
	}
	if q.Album != "" {
		where = append(where, `album = ?`)
		args = append(args, q.Album)
	}
	sqlText := `SELECT ` + trackColumns + ` FROM tracks`
	if len(where) > 0 {
		sqlText += ` WHERE ` + strings.Join(where, ` AND `)
	}
	sqlText += ` ORDER BY artist COLLATE NOCASE, album COLLATE NOCASE, disc_no, track_no, title, id LIMIT ? OFFSET ?`
	limit := q.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	args = append(args, limit, offset)

	rows, err := s.db.Query(ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Track, 0, len(rows.Values))
	for _, row := range rows.Values {
		out = append(out, scanTrack(row))
	}
	return out, nil
}

func (s *SQLite) ClearTracks(ctx context.Context) error {
	_, err := s.db.Execute(ctx, "DELETE FROM tracks")
	return err
}

func (s *SQLite) RemoveTracks(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	_, err := s.db.Execute(ctx, "DELETE FROM tracks WHERE id IN ("+placeholders+")", args...)
	return err
}

func (s *SQLite) GetTrack(ctx context.Context, id string) (domain.Track, error) {
	rows, err := s.db.Query(ctx, `SELECT `+trackColumns+` FROM tracks WHERE id = ?`, id)
	if err != nil {
		return domain.Track{}, err
	}
	if len(rows.Values) == 0 {
		return domain.Track{}, fmt.Errorf("track %q not found", id)
	}
	return scanTrack(rows.Values[0]), nil
}

func (s *SQLite) UpsertTrack(ctx context.Context, t domain.Track) error {
	_, err := s.db.Execute(ctx, `INSERT INTO tracks (`+trackColumns+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			title=excluded.title, artist=excluded.artist, album_artist=excluded.album_artist,
			album=excluded.album, track_no=excluded.track_no, disc_no=excluded.disc_no,
			year=excluded.year, genre=excluded.genre, duration=excluded.duration,
			path=excluded.path, format=excluded.format, bitrate=excluded.bitrate,
			sample_rate=excluded.sample_rate, size=excluded.size, cover_url=excluded.cover_url,
			match_score=excluded.match_score, status=excluded.status, updated_at=excluded.updated_at`,
		t.ID, t.Title, t.Artist, t.AlbumArtist, t.Album, t.TrackNo, t.DiscNo, t.Year,
		t.Genre, t.Duration, t.Path, t.Format, t.Bitrate, t.SampleRate, t.Size,
		t.CoverURL, t.MatchScore, t.Status, t.UpdatedAt)
	return err
}

func (s *SQLite) ListArtists(ctx context.Context) ([]domain.Artist, error) {
	rows, err := s.db.Query(ctx, `SELECT artist, COUNT(*), COUNT(DISTINCT album)
		FROM tracks WHERE artist <> '' GROUP BY artist ORDER BY artist COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Artist, 0, len(rows.Values))
	for _, row := range rows.Values {
		out = append(out, domain.Artist{Name: asString(row[0]), TrackCount: int(asInt64(row[1])), AlbumCount: int(asInt64(row[2]))})
	}
	return out, nil
}

func (s *SQLite) ListAlbums(ctx context.Context) ([]domain.Album, error) {
	rows, err := s.db.Query(ctx, `SELECT album, album_artist, MIN(year), COUNT(*), MAX(cover_url)
		FROM tracks WHERE album <> '' GROUP BY album, album_artist ORDER BY album COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Album, 0, len(rows.Values))
	for _, row := range rows.Values {
		out = append(out, domain.Album{
			Title:      asString(row[0]),
			Artist:     asString(row[1]),
			Year:       int(asInt64(row[2])),
			TrackCount: int(asInt64(row[3])),
			CoverURL:   asString(row[4]),
		})
	}
	return out, nil
}

func (s *SQLite) AddRoot(ctx context.Context, root domain.ScanRoot) (domain.ScanRoot, error) {
	_, err := s.db.Execute(ctx, `INSERT INTO roots (id, path, kind, file_count, last_scan, status)
		VALUES (?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET path=excluded.path, kind=excluded.kind`,
		root.ID, root.Path, root.Kind, root.FileCount, root.LastScan, root.Status)
	return root, err
}

func (s *SQLite) ListRoots(ctx context.Context) ([]domain.ScanRoot, error) {
	rows, err := s.db.Query(ctx, `SELECT id, path, kind, file_count, last_scan, status FROM roots ORDER BY path`)
	if err != nil {
		return nil, err
	}
	out := make([]domain.ScanRoot, 0, len(rows.Values))
	for _, row := range rows.Values {
		out = append(out, domain.ScanRoot{
			ID: asString(row[0]), Path: asString(row[1]), Kind: asString(row[2]),
			FileCount: int(asInt64(row[3])), LastScan: asString(row[4]), Status: asString(row[5]),
		})
	}
	return out, nil
}

func (s *SQLite) RemoveRoot(ctx context.Context, id string) error {
	_, err := s.db.Execute(ctx, "DELETE FROM roots WHERE id=?", id)
	return err
}

func (s *SQLite) UpdateRoot(ctx context.Context, root domain.ScanRoot) error {
	_, err := s.db.Execute(ctx, `UPDATE roots SET file_count=?, last_scan=?, status=? WHERE id=?`,
		root.FileCount, root.LastScan, root.Status, root.ID)
	return err
}

func (s *SQLite) UpsertJob(ctx context.Context, job domain.Job) error {
	_, err := s.db.Execute(ctx, `INSERT INTO jobs (id, type, status, message, progress, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET status=excluded.status, message=excluded.message,
			progress=excluded.progress, updated_at=excluded.updated_at`,
		job.ID, job.Type, job.Status, job.Message, job.Progress, job.CreatedAt, job.UpdatedAt)
	return err
}

func (s *SQLite) ListJobs(ctx context.Context) ([]domain.Job, error) {
	rows, err := s.db.Query(ctx, `SELECT id, type, status, message, progress, created_at, updated_at
		FROM jobs ORDER BY created_at DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Job, 0, len(rows.Values))
	for _, row := range rows.Values {
		out = append(out, domain.Job{
			ID: asString(row[0]), Type: asString(row[1]), Status: asString(row[2]),
			Message: asString(row[3]), Progress: asFloat64(row[4]),
			CreatedAt: asString(row[5]), UpdatedAt: asString(row[6]),
		})
	}
	return out, nil
}

func (s *SQLite) UpsertDownload(ctx context.Context, job domain.DownloadJob) error {
	_, err := s.db.Execute(ctx, `INSERT INTO downloads (id, url, kind, status, output, error, progress, total_bytes, done_bytes, created_at, updated_at, name, directory, quality)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET status=excluded.status, output=excluded.output,
			error=excluded.error, progress=excluded.progress, total_bytes=excluded.total_bytes,
			done_bytes=excluded.done_bytes, updated_at=excluded.updated_at,
			name=excluded.name, directory=excluded.directory, quality=excluded.quality`,
		job.ID, job.URL, job.Kind, job.Status, job.Output, job.Error, job.Progress,
		job.TotalBytes, job.DoneBytes, job.CreatedAt, job.UpdatedAt, job.Name, job.Directory, job.Quality)
	return err
}

func (s *SQLite) ListDownloads(ctx context.Context) ([]domain.DownloadJob, error) {
	rows, err := s.db.Query(ctx, `SELECT id, url, kind, status, output, error, progress, total_bytes, done_bytes, created_at, updated_at, name, directory, quality
		FROM downloads ORDER BY created_at DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	out := make([]domain.DownloadJob, 0, len(rows.Values))
	for _, row := range rows.Values {
		out = append(out, domain.DownloadJob{
			ID: asString(row[0]), URL: asString(row[1]), Kind: asString(row[2]),
			Status: asString(row[3]), Output: asString(row[4]), Error: asString(row[5]),
			Progress: asFloat64(row[6]), TotalBytes: asInt64(row[7]), DoneBytes: asInt64(row[8]),
			CreatedAt: asString(row[9]), UpdatedAt: asString(row[10]),
			Name: asString(row[11]), Directory: asString(row[12]), Quality: asString(row[13]),
		})
	}
	return out, nil
}

func (s *SQLite) SaveHighlight(ctx context.Context, h domain.Highlight) error {
	if err := validateHighlight(h); err != nil {
		return err
	}
	_, err := s.db.Execute(ctx, `INSERT INTO highlights (track_id, start, end) VALUES (?,?,?)
 ON CONFLICT(track_id) DO UPDATE SET start=excluded.start, end=excluded.end`, h.TrackID, h.Start, h.End)
	return err
}
func (s *SQLite) GetHighlight(ctx context.Context, trackID string) (*domain.Highlight, error) {
	rows, err := s.db.Query(ctx, `SELECT track_id, start, end FROM highlights WHERE track_id=?`, trackID)
	if err != nil {
		return nil, err
	}
	if len(rows.Values) == 0 {
		return nil, nil
	}
	row := rows.Values[0]
	return &domain.Highlight{TrackID: asString(row[0]), Start: asFloat64(row[1]), End: asFloat64(row[2])}, nil
}
func (s *SQLite) RemoveHighlight(ctx context.Context, trackID string) error {
	_, err := s.db.Execute(ctx, `DELETE FROM highlights WHERE track_id=?`, trackID)
	return err
}

func scanTrack(row []any) domain.Track {
	return domain.Track{
		ID: asString(row[0]), Title: asString(row[1]), Artist: asString(row[2]),
		AlbumArtist: asString(row[3]), Album: asString(row[4]), TrackNo: int(asInt64(row[5])),
		DiscNo: int(asInt64(row[6])), Year: int(asInt64(row[7])), Genre: asString(row[8]),
		Duration: asFloat64(row[9]), Path: asString(row[10]), Format: asString(row[11]),
		Bitrate: int(asInt64(row[12])), SampleRate: int(asInt64(row[13])), Size: asInt64(row[14]),
		CoverURL: asString(row[15]), MatchScore: asFloat64(row[16]), Status: asString(row[17]),
		UpdatedAt: asString(row[18]),
	}
}

func asString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}

func asInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	case nil:
		return 0
	default:
		return 0
	}
}

func asFloat64(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case int:
		return float64(x)
	case nil:
		return 0
	default:
		return 0
	}
}

func (s *SQLite) TrackAtPath(ctx context.Context, path string) (domain.Track, bool, error) {
	rows, err := s.db.Query(ctx, `SELECT `+trackColumns+` FROM tracks WHERE path = ? LIMIT 1`, path)
	if err != nil || len(rows.Values) == 0 {
		return domain.Track{}, false, err
	}
	return scanTrack(rows.Values[0]), true, nil
}
