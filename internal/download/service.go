package download

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"mutag/internal/domain"
	"mutag/internal/files"
	"mutag/internal/storage"
)

var errPaused = errors.New("下载已暂停")

type DownloadService struct {
	store   storage.Store
	dir     func() string
	client  *http.Client
	mu      sync.Mutex
	cancels map[string]context.CancelCauseFunc
	urls    map[string]string
	emit    func(domain.DownloadEvent)
}

func New(store storage.Store, dir func() string) *DownloadService {
	return &DownloadService{
		store:   store,
		dir:     dir,
		client:  &http.Client{Timeout: 0},
		cancels: map[string]context.CancelCauseFunc{},
		urls:    map[string]string{},
	}
}

func SetEmitter(s *DownloadService, fn func(domain.DownloadEvent)) {
	s.setEmitter(fn)
}

func (s *DownloadService) setEmitter(fn func(domain.DownloadEvent)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emit = fn
}

func (s *DownloadService) List(ctx context.Context) ([]domain.DownloadJob, error) {
	return s.store.ListDownloads(ctx)
}

func (s *DownloadService) Add(ctx context.Context, rawURL string) (domain.DownloadJob, error) {
	rawURL = strings.TrimSpace(rawURL)
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return domain.DownloadJob{}, fmt.Errorf("只支持 http/https URL")
	}

	kind := "page"
	if files.AudioFormat(u.Path) != "" {
		kind = "direct"
	}
	return s.enqueue(ctx, domain.DownloadJob{URL: rawURL, Kind: kind})
}

func (s *DownloadService) enqueue(ctx context.Context, job domain.DownloadJob) (domain.DownloadJob, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	job.ID = hashURL(job.URL + now)
	job.CreatedAt = now
	job.UpdatedAt = now
	return s.start(ctx, job)
}

func (s *DownloadService) start(ctx context.Context, job domain.DownloadJob) (domain.DownloadJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, running := range s.urls {
		if running == job.URL {
			return domain.DownloadJob{}, fmt.Errorf("相同链接正在下载")
		}
	}
	if s.cancels[job.ID] != nil {
		return domain.DownloadJob{}, fmt.Errorf("任务正在运行")
	}
	if job.Directory == "" {
		job.Directory = s.dir()
	}
	if !filepath.IsAbs(job.Directory) {
		return domain.DownloadJob{}, errors.New("请在设置中选择有效的下载目录")
	}
	job.Status = "pending"
	job.Error = ""
	if err := s.store.UpsertDownload(ctx, job); err != nil {
		return domain.DownloadJob{}, err
	}
	jobCtx, cancel := context.WithCancelCause(context.Background())
	s.cancels[job.ID] = cancel
	s.urls[job.ID] = job.URL
	go s.run(jobCtx, job)
	return job, nil
}

func (s *DownloadService) Resume(ctx context.Context, id string) error {
	jobs, err := s.List(ctx)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if job.ID == id && (job.Status == "paused" || job.Status == "failed" || job.Status == "canceled") {
			_, err = s.start(ctx, job)
			return err
		}
	}
	return fmt.Errorf("找不到可继续或重试的任务")
}

func (s *DownloadService) Pause(ctx context.Context, id string) error {
	return s.stop(id, errPaused)
}

func (s *DownloadService) Cancel(ctx context.Context, id string) error {
	return s.stop(id, context.Canceled)
}

func (s *DownloadService) stop(id string, cause error) error {
	s.mu.Lock()
	cancel := s.cancels[id]
	s.mu.Unlock()
	if cancel == nil {
		return fmt.Errorf("任务不存在或已结束")
	}
	cancel(cause)
	return nil
}

func (s *DownloadService) run(ctx context.Context, job domain.DownloadJob) {
	defer func() {
		s.mu.Lock()
		delete(s.cancels, job.ID)
		delete(s.urls, job.ID)
		s.mu.Unlock()
	}()

	if err := os.MkdirAll(job.Directory, 0o755); err != nil {
		s.fail(ctx, job, err)
		return
	}

	source, name := job.URL, downloadName(job.URL)
	client := *s.client
	partKey := job.URL
	switch job.Kind {
	case "music":
		var err error
		source, name, err = s.resolveSong(ctx, &job)
		if err != nil {
			s.fail(ctx, job, err)
			return
		}
		partKey = job.ID + job.Quality
		client.Timeout = 30 * time.Minute
		client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 || !musicHost(req.URL) {
				return errors.New("无效的音频重定向")
			}
			return nil
		}
	case "direct":
	default:
		s.fail(ctx, job, errors.New("请搜索歌曲或使用音频文件直链"))
		return
	}
	target := filepath.Join(job.Directory, name)
	part := filepath.Join(job.Directory, "."+hashURL(partKey)+".part")

	offset := int64(0)
	if info, err := os.Stat(part); err == nil {
		offset = info.Size()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		s.fail(ctx, job, err)
		return
	}
	req.Header.Set("User-Agent", "MuTag/0.1")
	if offset > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(offset, 10)+"-")
	}

	resp, err := client.Do(req)
	if err != nil {
		if job.Kind == "music" {
			var networkError *url.Error
			if errors.As(err, &networkError) {
				err = networkError.Err
			}
		}
		s.fail(ctx, job, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		s.fail(ctx, job, fmt.Errorf("下载失败: %s", resp.Status))
		return
	}
	if resp.StatusCode == http.StatusOK {
		offset = 0
	}

	if resp.StatusCode == http.StatusPartialContent && !strings.HasPrefix(resp.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", offset)) {
		s.fail(ctx, job, fmt.Errorf("服务器返回的续传位置不正确"))
		return
	}
	total := offset + resp.ContentLength
	if resp.ContentLength < 0 {
		total = 0
	}
	job.Progress = 0
	if total > 0 {
		job.Progress = float64(offset) / float64(total) * 100
	}
	job.Status = "downloading"
	job.TotalBytes = total
	job.DoneBytes = offset
	job.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_ = s.store.UpsertDownload(ctx, job)
	s.emitEvent(domain.DownloadEvent{ID: job.ID, Status: job.Status})

	flags := os.O_CREATE | os.O_WRONLY
	if offset == 0 {
		flags |= os.O_TRUNC
	} else {
		flags |= os.O_APPEND
	}
	f, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		s.fail(ctx, job, err)
		return
	}

	buf := make([]byte, 128<<10)
	last := time.Now()
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				f.Close()
				s.fail(ctx, job, err)
				return
			}
			job.DoneBytes += int64(n)
			if time.Since(last) > 500*time.Millisecond {
				last = time.Now()
				if total > 0 {
					job.Progress = float64(job.DoneBytes) / float64(total) * 100
				}
				job.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
				_ = s.store.UpsertDownload(ctx, job)
				s.emitEvent(domain.DownloadEvent{ID: job.ID, Status: job.Status, Progress: job.Progress})
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			f.Close()
			s.fail(ctx, job, readErr)
			return
		}
	}
	if err := f.Close(); err != nil {
		s.fail(ctx, job, err)
		return
	}
	if ctx.Err() != nil {
		s.fail(ctx, job, ctx.Err())
		return
	}
	if job.Kind == "music" {
		if err := verifyAudio(part, filepath.Ext(name)); err != nil {
			_ = os.Remove(part)
			s.fail(ctx, job, err)
			return
		}
	}
	// Serialize final names for simultaneous downloads with identical basenames.
	s.mu.Lock()
	target = uniquePath(target)
	if target == "" {
		err = fmt.Errorf("无法分配可用的下载文件名")
	} else {
		err = os.Rename(part, target)
	}
	s.mu.Unlock()
	if err != nil {
		s.fail(ctx, job, err)
		return
	}

	job.Status = "done"
	job.Progress = 100
	job.Output = target
	job.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_ = s.store.UpsertDownload(context.WithoutCancel(ctx), job)
	s.emitEvent(domain.DownloadEvent{ID: job.ID, Status: job.Status, Progress: 100})
}

func (s *DownloadService) fail(ctx context.Context, job domain.DownloadJob, err error) {
	job.Status = "failed"
	job.Error = err.Error()
	if ctx.Err() == context.Canceled {
		job.Status = "canceled"
		if errors.Is(context.Cause(ctx), errPaused) {
			job.Status = "paused"
		}
		job.Error = ""
	}
	job.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_ = s.store.UpsertDownload(context.WithoutCancel(ctx), job)
	s.emitEvent(domain.DownloadEvent{ID: job.ID, Status: job.Status, Error: job.Error})
}

func (s *DownloadService) emitEvent(event domain.DownloadEvent) {
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	if emit != nil {
		emit(event)
	}
}

func downloadName(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "download.bin"
	}
	name := path.Base(u.Path)
	if name == "." || name == "/" || name == "" {
		name = "download.bin"
	}
	name = files.SanitizeFilename(name)
	if filepath.Ext(name) == "" {
		name += ".bin"
	}
	return name
}

func uniquePath(target string) string {
	if _, err := os.Lstat(target); os.IsNotExist(err) {
		return target
	}
	ext := filepath.Ext(target)
	base := strings.TrimSuffix(target, ext)
	for i := 2; i < 1000; i++ {
		candidate := base + "-" + strconv.Itoa(i) + ext
		if _, err := os.Lstat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
	return ""
}

func hashURL(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}
