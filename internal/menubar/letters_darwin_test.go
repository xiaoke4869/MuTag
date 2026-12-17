//go:build darwin && !ios

package menubar

import (
	"math"
	"os"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"

	"mutag/internal/domain"
	"mutag/internal/lyrics"
)

func TestNativeLetterEntrances(t *testing.T) {
	if os.Getenv("MUTAG_TEST_MENUBAR") != "1" {
		t.Skip("set MUTAG_TEST_MENUBAR=1 to exercise AppKit")
	}
	for _, effect := range []string{"bounce", "focus"} {
		t.Run(effect, func(t *testing.T) {
			v := statusView{action: func(string) {}}
			defer mygo.RunOnMain(v.close)
			cfg := domain.MenuBarSettings{Enabled: true, Mode: "both", Width: 200, Animation: effect}
			state := domain.PlayerState{TrackID: "test", Status: "playing", QueueLength: 1, Duration: 16}
			cues := []lyrics.Cue{{Time: 0, Text: "第一句"}, {Time: 3, Text: "风把衬衫吹成了帆"}, {Time: 7, Text: "第三句"}, {Time: 11, Text: "第四句"}}
			draw := func() { d, _ := render(cfg, state, cues); v.draw(d, state.Position) }
			start := func() { state.Status = "playing"; state.Position = 0; draw(); state.Position = 3; draw() }
			has := func(layer objc.ID, key string) bool { return send(layer, "animationForKey:", ns(key)) != 0 }
			mygo.RunOnMain(func() {
				start()
				if v.entrance == 0 {
					t.Error("missing per-letter entrance")
					return
				}
				parts := send(v.entrance, "sublayers")
				if send(parts, "count") != 8 {
					t.Errorf("expected eight independently animated letters, got %d", send(parts, "count"))
					return
				}
				first, last := send(parts, "objectAtIndex:", 0), send(parts, "objectAtIndex:", 7)
				if !has(send(v.lyric, "layer"), "reveal") || has(send(v.clip, "layer"), "transition") {
					t.Error("expected letter animation without a whole-line transition")
				}
				if effect == "bounce" {
					if !has(first, "jump") || !has(last, "jump") {
						t.Error("letters must each bounce")
					}
					group := send(last, "animationForKey:", ns("jump"))
					child := send(send(group, "animations"), "firstObject")
					if objc.Send[float64](child, objc.RegisterName("beginTime")) <= 0 {
						t.Error("last letter should enter later")
					}
				} else {
					if send(first, "filters") == 0 || !has(first, "blur") {
						t.Error("focus needs an animated blur filter")
					}
					filter := send(send(first, "filters"), "firstObject")
					if objc.Send[float64](send(filter, "valueForKey:", ns("inputRadius")), objc.RegisterName("doubleValue")) != 0 {
						t.Error("model blur must end at zero")
					}
				}
				if send(first, "contents") == 0 || send(last, "contents") == 0 {
					t.Error("missing letter bitmap")
				}
				send(v.target, "mouseEntered:", objc.ID(0))
				if v.entrance != 0 || has(send(v.lyric, "layer"), "reveal") {
					t.Error("hover must cancel the entrance")
				}
				send(v.target, "mouseExited:", objc.ID(0))
				start()
				state.Status = "paused"
				draw()
				if v.entrance != 0 || has(send(v.lyric, "layer"), "reveal") {
					t.Error("pause should restore clear static text")
				}
				start()
				state.Position = 7
				state.Revision++
				draw()
				if v.entrance != 0 {
					t.Error("seek must snap to the current line")
				}
				start()
				cfg = effectiveSettings(cfg, false, true)
				state.Position = 7
				draw()
				if v.entrance != 0 {
					t.Error("reduced motion must disable both effects")
				}
				cfg.Animation = effect
				start()
			})
			time.Sleep(180 * time.Millisecond)
			mygo.RunOnMain(func() {
				if v.entrance == 0 {
					t.Error("entrance ended too early")
					return
				}
				parts := send(v.entrance, "sublayers")
				first := send(send(parts, "firstObject"), "presentationLayer")
				last := send(send(parts, "lastObject"), "presentationLayer")
				if first == 0 || last == 0 {
					t.Error("missing presentation layers")
					return
				}
				if effect == "bounce" {
					if objc.Send[float32](first, objc.RegisterName("opacity")) <= objc.Send[float32](last, objc.RegisterName("opacity")) {
						t.Error("individual letters must visibly enter at different times")
					}
				} else {
					radius := objc.Send[float64](send(first, "valueForKeyPath:", ns("filters.focus.inputRadius")), objc.RegisterName("doubleValue"))
					if radius <= 0 || radius >= 4.2 {
						t.Error("presentation blur should be clearing", radius)
					}
				}
			})
			time.Sleep(1170 * time.Millisecond)
			mygo.RunOnMain(func() {
				if v.entrance != 0 || has(send(v.lyric, "layer"), "reveal") {
					t.Error("entrance must release its layers when finished")
				}
			})
		})
	}
}

func TestNativeLetterLayout(t *testing.T) {
	if os.Getenv("MUTAG_TEST_MENUBAR") != "1" {
		t.Skip("set MUTAG_TEST_MENUBAR=1 to exercise AppKit")
	}
	mygo.RunOnMain(func() {
		v := statusView{action: func(string) {}}
		defer v.close()
		for _, tt := range []struct {
			text    string
			letters int
		}{
			{"风把衬衫吹成了帆", 8},
			{"风👩‍🎤é语", 4},
			{"音乐🇨🇳很好", 5},
			{"office at night", 0},
			{"مرحبا بالعالم", 0},
		} {
			d := display{width: 200, text: tt.text, playing: true}
			v.draw(d, 0)
			edges := letterEdges(v.lyric, 192)
			t.Log(tt.text, edges)
			if tt.letters > 0 && len(edges)-1 != tt.letters {
				t.Errorf("%q has %d parts, want %d", tt.text, len(edges)-1, tt.letters)
			}
			if len(edges) < 2 || edges[0] < 0 || edges[len(edges)-1] > 192 {
				t.Error("layout must stay within the visible image")
			}
			for i := 1; i < len(edges); i++ {
				if math.IsNaN(edges[i]) || edges[i] <= edges[i-1] {
					t.Error("invalid layer boundary")
				}
			}
		}
		for _, effect := range []string{"bounce", "focus"} {
			cfg := domain.MenuBarSettings{Enabled: true, Mode: "lyrics", Width: 140, Animation: effect, ScrollLong: true}
			cues := []lyrics.Cue{{Time: 0, Text: "开始"}, {Time: 2, Text: "风把衬衫吹成了帆，我们沿着暮色走远"}, {Time: 10, Text: "短句"}, {Time: 10.2, Text: "接续"}}
			state := domain.PlayerState{TrackID: "test", Status: "playing", QueueLength: 1, Duration: 15}
			draw := func() { d, _ := render(cfg, state, cues); v.draw(d, state.Position) }
			draw()
			state.Position = 2
			draw()
			if v.entrance == 0 || send(send(v.lyric, "layer"), "animationForKey:", ns("scroll")) == 0 {
				t.Error("long-line entrance must coexist with scrolling")
			}
			anim := send(send(v.lyric, "layer"), "animationForKey:", ns("reveal"))
			if duration := objc.Send[float64](anim, objc.RegisterName("duration")); duration > .45 {
				t.Error("entrance must finish before the scroll begins", duration)
			}
			state.Position = 10
			draw()
			if v.entrance != 0 {
				t.Error("brief cues must remain immediately readable")
			}
		}
	})
}
