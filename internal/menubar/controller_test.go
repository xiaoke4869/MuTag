package menubar

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"mutag/internal/domain"
	"mutag/internal/lyrics"
)

func TestPausedLyricsFollowCorrectionAndIgnoreOldLoads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		state := domain.PlayerState{TrackID: "A", Status: "playing", Position: .59}
		var last display
		var reads int
		type request struct {
			ctx   context.Context
			reply chan string
		}
		loads := make(chan request, 3)
		c := controller{
			wake: make(chan struct{}, 1),
			config: func() domain.MenuBarSettings {
				return domain.MenuBarSettings{Enabled: true, Width: 200, Mode: "both"}
			},
			state: func() domain.PlayerState { reads++; return state },
			draw:  func(d display, _ float64) { last = d },
			load: func(ctx context.Context, id string) []lyrics.Cue {
				reply := make(chan string, 1)
				loads <- request{ctx, reply}
				// Simulate a file read which finishes despite cancellation.
				return []lyrics.Cue{{Time: 0, Text: "first"}, {Time: .75, Text: <-reply}}
			},
		}
		go c.run(ctx)
		synctest.Wait()
		first := <-loads
		state.TrackID = "B"
		c.update()
		synctest.Wait()
		second := <-loads
		state.TrackID = "A"
		c.update()
		synctest.Wait()
		current := <-loads
		if first.ctx.Err() == nil || second.ctx.Err() == nil || current.ctx.Err() != nil {
			t.Fatal("only the latest request should be active")
		}
		current.reply <- "second"
		synctest.Wait()
		state.Status = "paused"
		c.update()
		synctest.Wait()
		if last.text != "first" || last.playing {
			t.Fatal("pause should update buttons immediately", last)
		}
		first.reply <- "old A"
		second.reply <- "old B"
		synctest.Wait()
		state.Position = .84
		c.update()
		synctest.Wait()
		if last.text != "second" || last.playing {
			t.Fatal("wrong paused lyric after correction", last)
		}
		before := reads
		time.Sleep(3 * time.Second)
		synctest.Wait()
		if reads != before {
			t.Fatal("paused controller should not poll")
		}
	})
}

func TestAnimationOnlyWhilePlaying(t *testing.T) {
	cues := []lyrics.Cue{{Time: 0, Text: "测试歌词"}}
	for _, effect := range []string{"bounce", "focus"} {
		cfg := domain.MenuBarSettings{Enabled: true, Mode: "lyrics", Width: 200, Animation: effect}
		state := domain.PlayerState{TrackID: "a", Status: "playing", QueueLength: 1, Duration: 30}
		d, _ := render(cfg, state, cues)
		if d.animation != effect {
			t.Fatalf("playing %s: %+v", effect, d)
		}
		state.Status = "paused"
		d, _ = render(cfg, state, cues)
		if d.animation != "none" {
			t.Fatalf("pause should disable %s: %+v", effect, d)
		}
	}
}
