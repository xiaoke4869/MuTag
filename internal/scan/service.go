package scan

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"mutag/internal/domain"
	"mutag/internal/files"
	"mutag/internal/storage"
)

type Reader interface {
	Read(context.Context, files.Ref) (domain.TagSet, error)
}

func SetReader(s *ScanService, r Reader) { s.reader = r }

type ScanService struct {
	reader  Reader
	store   storage.Store
	mu      sync.Mutex
	running map[string]context.CancelFunc
	emit    func(domain.ScanEvent)
}

func New(store storage.Store) *ScanService {
	return &ScanService{store: store, running: map[string]context.CancelFunc{}}
}

func SetEmitter(s *ScanService, fn func(domain.ScanEvent)) {
	s.setEmitter(fn)
}

func (s *ScanService) setEmitter(fn func(domain.ScanEvent)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emit = fn
}

func (s *ScanService) ChooseDirectory() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title: "选择音乐目录", Directory: true, ButtonLabel: "选择",
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (s *ScanService) ChooseDirectories() ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title: "选择音乐目录", Directory: true, Multiple: true, ButtonLabel: "添加",
	})
}

func (s *ScanService) AddRoot(ctx context.Context, path string) (domain.ScanRoot, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return domain.ScanRoot{}, fmt.Errorf("目录不能为空")
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	info, err := os.Stat(path)
	if err != nil {
		return domain.ScanRoot{}, fmt.Errorf("无法访问目录: %w", err)
	}
	if !info.IsDir() {
		return domain.ScanRoot{}, fmt.Errorf("%s 不是目录", path)
	}
	root := domain.ScanRoot{
		ID:     hashString(path),
		Path:   path,
		Kind:   "folder",
		Status: "idle",
	}
	return s.store.AddRoot(ctx, root)
}

func (s *ScanService) ListRoots(ctx context.Context) ([]domain.ScanRoot, error) {
	return s.store.ListRoots(ctx)
}

func (s *ScanService) IsRunning(rootID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running[rootID] != nil
}

// WhileIdle prevents a scan starting during a library reset.
func WhileIdle(s *ScanService, fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.running) > 0 {
		return fmt.Errorf("请等待扫描完成或取消扫描后再清空列表")
	}
	return fn()
}

// RemoveRoot forgets the scan location only. Indexed tracks and files stay intact.
func (s *ScanService) RemoveRoot(ctx context.Context, rootID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running[rootID] != nil {
		return fmt.Errorf("请先停止扫描")
	}
	return s.store.RemoveRoot(ctx, rootID)
}

func (s *ScanService) Start(ctx context.Context, rootID string) (domain.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running[rootID] != nil {
		return domain.Job{}, fmt.Errorf("目录正在扫描")
	}
	roots, err := s.store.ListRoots(ctx)
	if err != nil {
		return domain.Job{}, err
	}
	var root domain.ScanRoot
	found := false
	for _, r := range roots {
		if r.ID == rootID {
			root, found = r, true
			break
		}
	}
	if !found {
		return domain.Job{}, fmt.Errorf("扫描目录不存在")
	}
	if root.Kind != "folder" {
		return domain.Job{}, fmt.Errorf("当前骨架只支持桌面目录扫描；Android SAF 需要后续 Kotlin 模块")
	}

	jobCtx, cancel := context.WithCancel(context.Background())
	now := time.Now().UTC().Format(time.RFC3339)
	job := domain.Job{
		ID:        "scan-" + root.ID + "-" + strconv.FormatInt(time.Now().Unix(), 10),
		Type:      "scan",
		Status:    "running",
		Message:   "扫描 " + root.Path,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.store.UpsertJob(ctx, job); err != nil {
		cancel()
		return domain.Job{}, err
	}

	s.running[rootID] = cancel

	go s.run(jobCtx, root, job)
	return job, nil
}

func (s *ScanService) Cancel(ctx context.Context, rootID string) error {
	s.mu.Lock()
	cancel := s.running[rootID]
	s.mu.Unlock()
	if cancel == nil {
		return fmt.Errorf("没有正在进行的扫描")
	}
	cancel()
	return nil
}

func (s *ScanService) run(ctx context.Context, root domain.ScanRoot, job domain.Job) {
	defer func() {
		s.mu.Lock()
		delete(s.running, root.ID)
		s.mu.Unlock()
	}()

	s.emitEvent(domain.ScanEvent{RootID: root.ID, Status: "running", Current: root.Path})

	total := 0
	_ = filepath.WalkDir(root.Path, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || d.IsDir() {
			return nil
		}
		if files.IsAudio(d.Name()) {
			total++
		}
		return nil
	})

	done := 0
	var firstErr error
	err := filepath.WalkDir(root.Path, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() || !files.IsAudio(d.Name()) {
			return nil
		}

		if err := s.indexFile(ctx, path); err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return fmt.Errorf("更新曲库失败: %w", err)
		}
		done++
		if done%20 == 0 || done == total {
			percent := 0.0
			if total > 0 {
				percent = float64(done) / float64(total) * 100
			}
			s.emitEvent(domain.ScanEvent{
				RootID: root.ID, Status: "running", Done: done, Total: total,
				Current: path, Percent: percent,
			})
		}
		return nil
	})

	if err == nil && firstErr != nil {
		err = firstErr
	}
	status := "done"
	message := fmt.Sprintf("扫描完成，共 %d 个音频文件", done)
	if err != nil {
		status = "canceled"
		message = "扫描已取消"
		if ctx.Err() == nil {
			status = "failed"
			message = err.Error()
		}
	}

	root.FileCount = done
	root.LastScan = time.Now().UTC().Format(time.RFC3339)
	root.Status = status
	_ = s.store.UpdateRoot(context.WithoutCancel(ctx), root)

	job.Status = status
	job.Message = message
	job.Progress = 100
	job.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_ = s.store.UpsertJob(context.WithoutCancel(ctx), job)

	s.emitEvent(domain.ScanEvent{
		RootID: root.ID, Status: status, Done: done, Total: total,
		Percent: 100, Error: message,
	})
}

func (s *ScanService) emitEvent(event domain.ScanEvent) {
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	if emit != nil {
		emit(event)
	}
}

func trackFromFile(path string, size int64) domain.Track {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	artist, title, trackNo := parseName(base)
	id := hashString(path)
	return domain.Track{
		ID:        id,
		Title:     title,
		Artist:    artist,
		Album:     "未整理",
		TrackNo:   trackNo,
		Path:      path,
		Format:    files.AudioFormat(path),
		Size:      size,
		Status:    "untagged",
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
}

func parseName(base string) (artist, title string, trackNo int) {
	base = strings.TrimSpace(base)

	// "01 - Artist - Title" or "01. Artist - Title"
	if i := strings.IndexAny(base, " .-"); i > 0 {
		if n, err := strconv.Atoi(strings.TrimSpace(base[:i])); err == nil && n >= 0 && n < 1000 {
			rest := strings.TrimLeft(base[i:], " .-")
			rest = strings.TrimSpace(rest)
			if rest != "" {
				trackNo = n
				base = rest
			}
		}
	}

	if parts := strings.SplitN(base, " - ", 2); len(parts) == 2 {
		artist = strings.TrimSpace(parts[0])
		title = strings.TrimSpace(parts[1])
	} else if parts := strings.SplitN(base, " – ", 2); len(parts) == 2 {
		artist = strings.TrimSpace(parts[0])
		title = strings.TrimSpace(parts[1])
	} else {
		title = base
	}
	if title == "" {
		title = "未知曲目"
	}
	return artist, title, trackNo
}

func hashString(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

// A rename keeps its original ID so player queues and tag snapshots stay valid.
// A new file at the old path must receive a different ID.
func (s *ScanService) indexFile(ctx context.Context, path string) error {
	unlock := s.store.LockTrackChanges()
	defer unlock()
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	indexed, ok, err := s.store.TrackAtPath(ctx, path)
	if err != nil {
		return err
	}
	if ok && indexed.Status != "missing" {
		if indexed.Size == info.Size() && (indexed.Duration > 0 || s.reader == nil) {
			return nil
		}
		if s.reader != nil {
			if set, err := s.reader.Read(ctx, files.NewPathRef(path)); err == nil && set.Duration > 0 {
				indexed.Duration = set.Duration
			}
		}
		indexed.Size = info.Size()
		return s.store.UpsertTrack(ctx, indexed)
	}
	t := trackFromFile(path, info.Size())
	if ok {
		t.ID = indexed.ID
	} else {
		for n := 1; ; n++ {
			if _, err := s.store.GetTrack(ctx, t.ID); err != nil {
				break
			}
			t.ID = hashString(path + "\x00" + strconv.Itoa(n))
		}
	}
	if s.reader != nil {
		if set, err := s.reader.Read(ctx, files.NewPathRef(path)); err == nil {
			t.Duration = set.Duration
			if set.Title != "" {
				t.Title = set.Title
			}
			if set.Artist != "" {
				t.Artist = set.Artist
			}
			if set.Album != "" {
				t.Album = set.Album
			}
			if set.TrackNo > 0 {
				t.TrackNo = set.TrackNo
			}
			t.AlbumArtist, t.DiscNo, t.Genre, t.Year = set.AlbumArtist, set.DiscNo, set.Genre, set.Year
		}
	}
	return s.store.UpsertTrack(ctx, t)
}
