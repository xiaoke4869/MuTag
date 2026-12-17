package player

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/audio"

	"mutag/internal/domain"
)

func TestPauseRechecksPositionOnce(t *testing.T) {
	for _, action := range []string{"pause", "toggle", "seek", "stop", "reset"} {
		t.Run(action, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				stream := audio.NewSound(48000, 1, make([]float32, 48000)).NewPlayer()
				defer stream.Close()
				events := make(chan domain.PlayerState, 4)
				p := &PlayerService{player: stream, status: "playing", emit: func(s domain.PlayerState) {
					events <- s
				}}
				pause := p.Pause
				if action == "toggle" {
					pause = p.Toggle
				}
				if err := pause(t.Context()); err != nil {
					t.Fatal(err)
				}
				if initial := <-events; initial.Status != "paused" || initial.Position != 0 {
					t.Fatal("missing initial pause", initial)
				}
				// Simulate the buffered audio advancing past a lyric boundary.
				stream.Seek(250 * time.Millisecond)
				time.Sleep(349 * time.Millisecond)
				synctest.Wait()
				if len(events) != 0 {
					t.Fatal("premature correction", len(events))
				}
				switch action {
				case "seek":
					if err := p.Seek(t.Context(), .75); err != nil {
						t.Fatal(err)
					}
				case "stop":
					if err := p.Stop(t.Context()); err != nil {
						t.Fatal(err)
					}
				case "reset":
					Reset(p)
				}
				time.Sleep(time.Millisecond)
				synctest.Wait()
				if len(events) != 1 {
					t.Fatal("expected one correction or superseding event", len(events))
				}
				final := <-events
				if (action == "pause" || action == "toggle") && (final.Position != .25 || final.Status != "paused") {
					t.Fatal("did not read final position", final)
				}
				time.Sleep(time.Second)
				synctest.Wait()
				if len(events) != 0 {
					t.Fatal("unexpected repeat", len(events))
				}
			})
		})
	}
}
