package tags

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// Rename takes the exact basename previewed in the UI, without the extension.
// Neither a directory nor a replacement extension is accepted from the client.
func (s *TagsService) Rename(ctx context.Context, trackID, stem string) (string, error) {
	unlock := s.store.LockTrackChanges()
	defer unlock()
	t, err := s.store.GetTrack(ctx, trackID)
	if err != nil {
		return "", err
	}
	stem = strings.TrimSpace(stem)
	if stem == "" || strings.HasPrefix(stem, ".") || strings.HasSuffix(stem, ".") ||
		strings.ContainsAny(stem, "/\\:*?\"<>|") || strings.IndexFunc(stem, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("文件名为空或含有无效字符")
	}
	ext := filepath.Ext(t.Path)
	if ext == "" || t.Status == "missing" {
		return "", fmt.Errorf("找不到原音乐文件")
	}
	old := strings.TrimSuffix(t.Path, ext)
	next := filepath.Join(filepath.Dir(t.Path), stem)
	if old == next {
		return t.Path, nil
	}
	if _, found, err := s.store.TrackAtPath(ctx, next+ext); err != nil {
		return "", err
	} else if found {
		return "", fmt.Errorf("曲库中已有同名文件")
	}
	var moves []string
	for _, suffix := range []string{ext, ".lrc", ".cover.jpg", ".cover.png"} {
		info, err := os.Lstat(old + suffix)
		if os.IsNotExist(err) && suffix != ext {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("仅能重命名普通文件")
		}
		if _, err := os.Lstat(next + suffix); err == nil {
			return "", fmt.Errorf("文件已存在：%s", stem+suffix)
		} else if !os.IsNotExist(err) {
			return "", err
		}
		moves = append(moves, suffix)
	}
	rollback := func(cause error, count int) error {
		for i := count - 1; i >= 0; i-- {
			suffix := moves[i]
			if err := moveExclusive(next+suffix, old+suffix); err != nil {
				cause = errors.Join(cause, fmt.Errorf("回滚 %s 失败: %w", next+suffix, err))
			}
		}
		return cause
	}
	for i, suffix := range moves {
		if err := moveExclusive(old+suffix, next+suffix); err != nil {
			return "", rollback(err, i)
		}
	}
	t.Path = next + ext
	t.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := s.store.UpsertTrack(ctx, t); err != nil {
		return "", rollback(err, len(moves))
	}
	if before, ok := s.snapshots[t.ID]; ok {
		before.track.Path = t.Path
		s.snapshots[t.ID] = before
	}
	return t.Path, nil
}
