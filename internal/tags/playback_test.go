package tags

import (
	"testing"

	"mutag/internal/domain"
)

func TestPlaybackTextAfterSidecarWrite(t *testing.T) {
	s, _ := sideTest(t)
	patch := domain.TagPatch{TrackID: "1", SidecarOnly: true, WriteSidecar: true, Lyrics: "[00:01]updated"}
	if _, err := s.Apply(t.Context(), patch); err != nil {
		t.Fatal(err)
	}
	text, err := s.PlaybackText(t.Context(), "1")
	if err != nil || text.Source != "sidecar" || text.Sidecar != patch.Lyrics {
		t.Fatal(text, err)
	}
	if err := s.Undo(t.Context(), "1"); err != nil {
		t.Fatal(err)
	}
	if text, err := s.PlaybackText(t.Context(), "1"); err != nil || text.Source != "" || text.Sidecar != "" {
		t.Fatal(text, err)
	}
}
