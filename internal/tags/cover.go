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
	_, native := s.tagger.(*RustTagger)
	return coverURL(track.Path, native), nil
}

// Artwork supplies the media controls with the same local cover as the editor.
func Artwork(path string) []byte {
	_, encoded, ok := strings.Cut(coverURL(path, true), ";base64,")
	if !ok {
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil
	}
	return data
}

func coverURL(path string, native bool) string {
	if native {
		if url, err := tagsnative.Cover(path); err == nil && url != "" {
			return url
		}
	}
	stem := strings.TrimSuffix(path, filepath.Ext(path))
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
			return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data)
		}
	}
	return ""
}
