package tags

import (
	"context"
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	tagsnative "mutag/native/tags"
)

// Cover resolves artwork only for the requested track. Don't put image data
// in the library index or in the frequently polled player state.
func (s *TagsService) Cover(ctx context.Context, trackID string) (string, error) {
	track, err := s.store.GetTrack(ctx, trackID)
	if err != nil || track.Path == "" {
		return "", err
	}
	if _, ok := s.tagger.(*RustTagger); ok {
		if url, err := tagsnative.Cover(track.Path); err == nil && url != "" {
			return url, nil
		}
	}
	stem := strings.TrimSuffix(track.Path, filepath.Ext(track.Path))
	for _, suffix := range []string{".cover.jpg", ".cover.png"} {
		path := stem + suffix
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 12<<20 {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		kind := http.DetectContentType(data)
		if kind == "image/jpeg" || kind == "image/png" {
			return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data), nil
		}
	}
	return "", nil
}
