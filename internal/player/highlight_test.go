package player

import (
	"context"
	"io"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"mutag/internal/domain"
	"mutag/internal/storage"
)

// Validate sample boundaries separately from the real output device.
type testDecoder struct{ pos int64 }

func (*testDecoder) SampleRate() int             { return 100 }
func (*testDecoder) Channels() int               { return 2 }
func (*testDecoder) Len() int64                  { return 1000 }
func (d *testDecoder) SetPosition(p int64) error { d.pos = p; return nil }
func (d *testDecoder) Read(b []float32) (int, error) {
	for i := range b {
		b[i] = float32(d.pos + int64(i/2))
	}
	d.pos += int64(len(b) / 2)
	return len(b), nil
}
func TestRangeDecoder(t *testing.T) {
	d := &rangeDecoder{Decoder: &testDecoder{}, end: 150}
	if err := d.SetPosition(125); err != nil {
		t.Fatal(err)
	}
	b := make([]float32, 100)
	n, err := d.Read(b)
	if n != 50 || err != io.EOF || b[0] != 125 || b[49] != 149 || d.Len() != 150 {
		t.Fatal(n, err, b)
	}
	if n, err = d.Read(b); n != 0 || err != io.EOF {
		t.Fatal(n, err)
	}
	d.SetPosition(100)
	if n, err = d.Read(b[:20]); n != 20 || err != nil {
		t.Fatal(n, err)
	}
}
func highlightPlayer(t *testing.T) *PlayerService {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sample.wav")
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=3", path).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	store := storage.NewMemory()
	for _, id := range []string{"a", "b"} {
		if err := store.UpsertTrack(t.Context(), domain.Track{ID: id, Path: path, Duration: 3}); err != nil {
			t.Fatal(err)
		}
	}
	p := New(store)
	p.volume = 0
	t.Cleanup(func() { Reset(p) })
	return p
}
func TestHighlightSavePlaybackAndSettings(t *testing.T) {
	p := highlightPlayer(t)
	ctx := t.Context()
	p.SetQueue(ctx, []string{"a", "b"}, 0)
	if _, err := p.Play(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	p.Pause(ctx)
	p.Seek(ctx, .9)
	if err := p.SaveHighlight(ctx, "b", 1, 2); err == nil {
		t.Fatal("stale track accepted")
	}
	for _, r := range [][2]float64{{-1, 1}, {1, 1}, {0, 4}, {math.NaN(), 1}, {0, math.Inf(1)}} {
		if err := p.SaveHighlight(ctx, "a", r[0], r[1]); err == nil {
			t.Fatal("invalid range accepted", r)
		}
	}
	if err := p.SaveHighlight(ctx, "a", 1, 2); err != nil {
		t.Fatal(err)
	}
	if got := p.State(); got.Highlight == nil || got.Highlight.Start != 1 || got.Duration != 3 || got.Status != "paused" || math.Abs(got.Position-.9) > .01 {
		t.Fatal(got)
	}
	old := p.player
	SetPlayHighlights(p, true)
	p.onEnd(old)
	if got := p.State(); got.Position != 1 || got.Status != "paused" || got.TrackID != "a" || p.player.Duration() != 2*time.Second {
		t.Fatal(got)
	}
	p.Seek(ctx, 0)
	if got := p.State(); got.Position != 1 {
		t.Fatal(got)
	}
	p.Seek(ctx, 3)
	if got := p.State(); got.Position >= 2 {
		t.Fatal(got)
	}
	if err := p.SaveHighlight(ctx, "a", .5, 1.5); err != nil {
		t.Fatal(err)
	}
	if h, _ := p.store.GetHighlight(ctx, "a"); h == nil || h.Start != .5 || h.End != 1.5 {
		t.Fatal(h)
	}
	SetPlayHighlights(p, false)
	if p.player.Duration() != 3*time.Second {
		t.Fatal("full duration not restored")
	}
	if _, err := p.Play(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	p.Pause(ctx)
	p.Seek(ctx, 0)
	if p.State().Position != 0 {
		t.Fatal("disabled preference still skips intro")
	}
	if err := p.RemoveHighlight(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if p.State().Highlight != nil {
		t.Fatal("highlight not removed")
	}
}
func TestSeekAfterPlaybackStoppedRestartsAtPosition(t *testing.T) {
	p := highlightPlayer(t)
	ctx := t.Context()
	if _, err := p.Play(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if err := p.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if err := p.Seek(ctx, 1.25); err != nil {
		t.Fatal(err)
	}
	got := p.State()
	if got.TrackID != "a" || got.Status != "playing" || math.Abs(got.Position-1.25) > .05 {
		t.Fatalf("seek did not restart the current track at the requested position: %+v", got)
	}
}

func TestHighlightEndsWithoutStatePollingInEveryMode(t *testing.T) {
	p := highlightPlayer(t)
	ctx := t.Context()
	if err := p.store.SaveHighlight(ctx, domain.Highlight{TrackID: "a", Start: 1, End: 1.4}); err != nil {
		t.Fatal(err)
	}
	SetPlayHighlights(p, true)
	for _, mode := range []string{"order", "repeat", "shuffle", "single"} {
		t.Run(mode, func(t *testing.T) {
			p.SetMode(ctx, mode)
			p.SetQueue(ctx, []string{"a", "b"}, 0)
			if _, err := p.Play(ctx, "a"); err != nil {
				t.Fatal(err)
			}
			p.mu.Lock()
			old := p.player
			initial := p.revision
			p.mu.Unlock()
			if old.Duration() != 1400*time.Millisecond {
				t.Fatal("decoder not bounded", old.Duration())
			}
			deadline := time.Now().Add(4 * time.Second)
			advanced := false
			for time.Now().Before(deadline) {
				time.Sleep(20 * time.Millisecond)
				p.mu.Lock()
				advanced = p.revision > initial
				p.mu.Unlock()
				if advanced {
					break
				}
			}
			p.Pause(context.Background())
			got := p.State()
			want := "b"
			if mode == "single" {
				want = "a"
			}
			if !advanced || got.TrackID != want || got.Duration != 3 {
				t.Fatal("automatic end", got)
			}
			before := got.Revision
			p.onEnd(old)
			if p.State().Revision != before {
				t.Fatal("stale callback advanced newer stream")
			}
		})
	}
	p.SetMode(ctx, "order")
	p.SetQueue(ctx, []string{"a"}, 0)
	p.Play(ctx, "a")
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		p.mu.Lock()
		done := p.status == "stopped"
		p.mu.Unlock()
		if done {
			return
		}
	}
	t.Fatal("order did not stop at last highlighted song")
}
