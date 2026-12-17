package tags

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo/netproxy"

	"mutag/internal/domain"
	"mutag/internal/filecover"
	"mutag/internal/files"
	tagsnative "mutag/native/tags"
)

// RustTagger adapts the loft-based native library to the Tagger seam.
type RustTagger struct {
	client     *http.Client
	ID3Version string
}

func NewRustTagger() *RustTagger {
	return &RustTagger{
		// Cover Art Archive redirects to other hosts. Resolve the system
		// proxy for each hop, just like the webview loading the preview.
		client:     &http.Client{Transport: netproxy.Transport(), Timeout: 20 * time.Second},
		ID3Version: "2.3",
	}
}

// EnableNative switches the service to the Rust tagger when the library can be
// loaded. Callers keep the no-op tagger when this returns an error.
func (s *TagsService) EnableNative() error {
	if err := tagsnative.Available(); err != nil {
		return err
	}
	s.setTagger(NewRustTagger())
	return nil
}

func (t *RustTagger) Read(ctx context.Context, ref files.Ref) (domain.TagSet, error) {
	if err := ctx.Err(); err != nil {
		return domain.TagSet{}, err
	}
	path := ref.DisplayPath()
	if path == "" {
		return domain.TagSet{}, fmt.Errorf("该记录没有本地文件路径")
	}
	set, err := tagsnative.Read(path)
	if err != nil {
		return domain.TagSet{}, err
	}
	return domain.TagSet{
		Duration:    set.Duration,
		Title:       set.Title,
		Artist:      set.Artist,
		AlbumArtist: set.AlbumArtist,
		Album:       set.Album,
		TrackNo:     set.TrackNo,
		DiscNo:      set.DiscNo,
		Year:        set.Year,
		Genre:       set.Genre,
		Comment:     set.Comment,
		Lyrics:      set.Lyrics,
		HasCover:    set.HasCover,
		Path:        set.Path,
		Format:      set.Format,
	}, nil
}

func (t *RustTagger) Write(ctx context.Context, ref files.Ref, patch domain.TagPatch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path := ref.DisplayPath()
	if path == "" {
		return fmt.Errorf("该记录没有本地文件路径")
	}

	if patch.Fields == nil {
		patch.Fields = map[string]string{}
	}
	nativePatch := tagsnative.Patch{
		Fields:       patch.Fields,
		CoverFile:    patch.CoverURL, // TagsService has staged the local file.
		RewriteCover: patch.RewriteCover,
		Lyrics:       patch.Lyrics,
		Overwrite:    patch.Overwrite,
		ID3Version:   t.ID3Version,
	}

	if _, err := tagsnative.Write(path, nativePatch); err != nil {
		return err
	}
	filecover.Notify(path)
	return nil
}

func (t *RustTagger) Snapshot(ctx context.Context, ref files.Ref) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	path := ref.DisplayPath()
	if path == "" {
		return "", fmt.Errorf("该记录没有本地文件路径")
	}
	return tagsnative.Snapshot(path)
}

func (t *RustTagger) Restore(ctx context.Context, ref files.Ref, snapshot string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path := ref.DisplayPath()
	if path == "" {
		return fmt.Errorf("该记录没有本地文件路径")
	}
	_, err := tagsnative.Restore(path, snapshot)
	if err == nil {
		filecover.Notify(path)
	}
	return err
}

func (t *RustTagger) prepareCover(ctx context.Context, rawURL string) (string, func(), error) {
	rawURL = strings.TrimSpace(rawURL)
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		info, err := os.Stat(rawURL)
		if err != nil || info.IsDir() {
			return "", func() {}, fmt.Errorf("不支持的封面地址: %s", rawURL)
		}
		return rawURL, func() {}, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", func() {}, fmt.Errorf("封面请求无效: %w", err)
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return "", func() {}, fmt.Errorf("下载封面失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", func() {}, fmt.Errorf("下载封面失败: HTTP %s", resp.Status)
	}

	const maxCoverBytes = 12 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCoverBytes+1))
	if err != nil {
		return "", func() {}, fmt.Errorf("读取封面失败: %w", err)
	}
	if len(data) == 0 {
		return "", func() {}, fmt.Errorf("下载封面失败: 响应为空")
	}
	if len(data) > maxCoverBytes {
		return "", func() {}, fmt.Errorf("下载封面失败: 封面超过 12 MB")
	}

	if kind := http.DetectContentType(data); kind != "image/png" && kind != "image/jpeg" {
		return "", func() {}, fmt.Errorf("封面不是有效的 PNG 或 JPEG")
	}
	file, err := os.CreateTemp("", "mutag-cover-*")
	if err != nil {
		return "", func() {}, fmt.Errorf("创建封面临时文件失败: %w", err)
	}
	name := file.Name()
	cleanup := func() { _ = os.Remove(name) }
	if _, err := file.Write(data); err != nil {
		file.Close()
		cleanup()
		return "", func() {}, fmt.Errorf("写入封面临时文件失败: %w", err)
	}
	if err := file.Close(); err != nil {
		cleanup()
		return "", func() {}, fmt.Errorf("关闭封面临时文件失败: %w", err)
	}
	return name, cleanup, nil
}
