package tags

import "context"

// PlaybackText also carries the session's last write target to a new WebView.
type PlaybackText struct {
	Embedded string `json:"embedded"`
	Sidecar  string `json:"sidecar"`
	Source   string `json:"source"`
}

func (s *TagsService) PlaybackText(ctx context.Context, id string) (PlaybackText, error) {
	set, source, err := PlaybackLyrics(ctx, s, id)
	return PlaybackText{Embedded: set.Embedded, Sidecar: set.Sidecar, Source: source}, err
}
