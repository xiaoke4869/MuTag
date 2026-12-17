//go:build darwin && !ios

package menubar

import (
	"bytes"
	"encoding/xml"
	"os"
	"testing"
	"time"

	"mutag/internal/domain"
	"mutag/internal/lyrics"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

func TestMenuBarMark(t *testing.T) {
	var svg struct {
		XMLName xml.Name `xml:"svg"`
		Path    struct {
			D      string `xml:"d,attr"`
			Stroke string `xml:"stroke,attr"`
		} `xml:"path"`
	}
	if err := xml.Unmarshal(menuBarMark, &svg); err != nil {
		t.Fatal(err)
	}
	if svg.Path.Stroke != "#fff" || svg.Path.D == "" || bytes.Contains(menuBarMark, []byte("<image")) {
		t.Fatal("expected white vector waveform")
	}
}

// Opt in from a logged-in desktop. AppKit's event loop must own the main thread.
func TestMain(m *testing.M) {
	if os.Getenv("MUTAG_TEST_MENUBAR") != "1" {
		os.Exit(m.Run())
	}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	result := make(chan int, 1)
	mygo.App.WhenReady(func() {
		go func() {
			result <- m.Run()
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
	os.Exit(<-result)
}

// Dispatch through the window so a view covering a button will intercept the
// click just as it would for a user. NSButton tracks mouse-up synchronously.
func clickButton(b objc.ID) {
	type point struct{ X, Y float64 }
	app := send(class("NSApplication"), "sharedApplication")
	win := send(b, "window")
	f := objc.Send[rect](b, objc.RegisterName("bounds"))
	p := objc.Send[point](b, objc.RegisterName("convertPoint:toView:"), point{f.Width / 2, f.Height / 2}, objc.ID(0))
	now := objc.Send[float64](send(class("NSProcessInfo"), "processInfo"), objc.RegisterName("systemUptime"))
	event := func(kind int) objc.ID {
		return send(class("NSEvent"), "mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:",
			kind, p, 0, now, send(win, "windowNumber"), objc.ID(0), 0, 1, float32(1))
	}
	down, up := event(1), event(2)
	send(app, "postEvent:atStart:", up, false)
	send(app, "postEvent:atStart:", down, true)
}

func TestNativeButtons(t *testing.T) {
	if os.Getenv("MUTAG_TEST_MENUBAR") != "1" {
		t.Skip("set MUTAG_TEST_MENUBAR=1 to exercise AppKit")
	}
	events := make(chan string, 8)
	v := statusView{action: func(action string) { events <- action }}
	defer mygo.RunOnMain(v.close)
	d := display{width: 200, text: "测试当前歌词", tip: "MuTag", controls: true, enabled: true, playing: true}
	frame := func(id objc.ID) rect { return objc.Send[rect](id, objc.RegisterName("frame")) }
	mygo.RunOnMain(func() {
		v.draw(d, 0)
		if v.item == 0 || send(v.root, "window") == 0 {
			t.Error("status item is not attached")
			return
		}
		if f := frame(v.root); f.Width != 200 || f.Height < 20 {
			t.Errorf("unexpected status view %+v", f)
		}
		if send(v.clip, "isHidden") != 0 || send(v.buttons[0], "isHidden") == 0 {
			t.Error("expected lyrics before hover")
		}
		send(v.target, "mouseEntered:", objc.ID(0))
		if send(v.clip, "isHidden") == 0 {
			t.Error("lyric remained visible on hover")
		}
		for i, b := range v.buttons {
			f := frame(b)
			if send(b, "menu") != 0 {
				t.Errorf("button %d should not open the context menu", i)
			}
			if f.Width < 20 || f.Height < 20 || send(v.root, "hitTest:", struct{ X, Y float64 }{f.X + f.Width/2, f.Y + f.Height/2}) != b {
				t.Errorf("invalid hit area %d %+v", i, f)
			}
			icon := send(b, "image")
			if icon == 0 || send(icon, "isValid") == 0 {
				t.Errorf("missing image %d", i)
			} else if i == 0 {
				size := objc.Send[struct{ Width, Height float64 }](icon, objc.RegisterName("size"))
				if send(icon, "isTemplate") != 0 || size.Width != 18 || size.Height != 18 {
					t.Error("expected the untinted 18 pt MuTag waveform")
				}
			} else if send(icon, "isTemplate") == 0 {
				t.Errorf("symbol %d should use monochrome template rendering", i)
			}
		}
	})
	if t.Failed() {
		return
	}
	// Let AppKit register the new status window before posting events to it.
	time.Sleep(150 * time.Millisecond)
	for i, want := range []string{"show-main", "prev", "toggle", "next"} {
		mygo.RunOnMain(func() { clickButton(v.buttons[i]) })
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("button %d sent %q, want %q", i, got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("button %d did not receive click", i)
		}
	}
	mygo.RunOnMain(func() {
		d.playing = false
		d.text = ""
		v.draw(d, 0)
		if frame(v.root).Width != 200 || frame(v.buttons[2]).X != 100 || send(v.buttons[2], "isHidden") != 0 {
			t.Error("pause moved the play button")
		}
		d.text = "恢复歌词"
		v.draw(d, 0)
		if send(v.clip, "isHidden") == 0 {
			t.Error("lyric update dismissed controls during hover")
		}
		send(v.target, "mouseExited:", objc.ID(0))
		if send(v.clip, "isHidden") != 0 || send(v.buttons[2], "isHidden") == 0 {
			t.Error("exit did not restore lyrics")
		}
		d.width, d.text = 0, ""
		v.draw(d, 0)
		if frame(v.root).Width != 104 || send(v.buttons[0], "isHidden") != 0 {
			t.Error("compact layout")
		}
		v.draw(display{}, 0)
		if v.item != 0 {
			t.Error("status item remained mounted")
		}
		v.draw(d, 0)
	})
}

func TestNativeMenuModes(t *testing.T) {
	if os.Getenv("MUTAG_TEST_MENUBAR") != "1" {
		t.Skip("set MUTAG_TEST_MENUBAR=1 to exercise AppKit")
	}
	mygo.RunOnMain(func() {
		v := statusView{action: func(string) {}}
		defer v.close()
		cfg := domain.MenuBarSettings{Enabled: true, Mode: "both", Width: 100, HidePaused: true, Fade: true}
		state := domain.PlayerState{TrackID: "A", QueueLength: 1, Status: "playing", Duration: 10}
		cues := []lyrics.Cue{{Time: 0, Text: "短句"}, {Time: 2, Text: "下一句"}}
		draw := func() {
			d, _ := render(cfg, state, cues)
			v.draw(d, state.Position)
		}
		draw()
		send(v.target, "mouseEntered:", objc.ID(0))
		state.Position = 2
		draw()
		if send(v.clip, "isHidden") == 0 || send(send(v.clip, "layer"), "animationForKey:", ns("transition")) != 0 {
			t.Error("line change exposed lyrics during hover")
		}
		for _, width := range []int{100, 200, 280} {
			cfg.Width = width
			draw()
			first := objc.Send[rect](v.buttons[0], objc.RegisterName("frame"))
			last := objc.Send[rect](v.buttons[3], objc.RegisterName("frame"))
			if first.X != float64(width-96)/2 || last.X+last.Width != float64(width+96)/2 {
				t.Errorf("buttons should be a fixed centered group at lyric width %d: first=%+v last=%+v", width, first, last)
			}
		}
		for _, status := range []string{"playing", "paused", "playing"} {
			state.Status = status
			draw()
			for i, button := range v.buttons {
				f := objc.Send[rect](button, objc.RegisterName("frame"))
				if send(v.root, "hitTest:", struct{ X, Y float64 }{f.X + f.Width/2, 10}) != button {
					t.Errorf("button %d was covered while %s", i, status)
					break
				}
			}
		}
		cfg.Mode = "lyrics"
		draw()
		if send(v.clip, "isHidden") != 0 || send(v.lyric, "toolTip") == 0 || send(v.buttons[0], "isHidden") == 0 {
			t.Error("lyrics-only mode should keep the lyric and tooltip on hover")
		}
		cfg.Mode = "controls"
		draw()
		send(v.target, "mouseExited:", objc.ID(0))
		if send(v.clip, "isHidden") == 0 || send(v.buttons[2], "isHidden") != 0 {
			t.Error("controls-only mode should keep controls after exit")
		}
		state = domain.PlayerState{}
		draw()
		if send(v.buttons[0], "isHidden") != 0 || send(v.buttons[2], "isHidden") == 0 || send(v.buttons[2], "isEnabled") != 0 {
			t.Error("empty queue should show only the app icon")
		}
	})
}

func TestNativeLyricMotion(t *testing.T) {
	if os.Getenv("MUTAG_TEST_MENUBAR") != "1" {
		t.Skip("set MUTAG_TEST_MENUBAR=1 to exercise AppKit")
	}
	v := statusView{action: func(string) {}}
	defer mygo.RunOnMain(v.close)
	cfg := domain.MenuBarSettings{Enabled: true, Mode: "both", Width: 140, ScrollLong: true, Fade: true}
	state := domain.PlayerState{TrackID: "test", QueueLength: 1, Status: "playing", Duration: 12}
	cues := []lyrics.Cue{{Time: 0, Text: "起风了"}, {Time: 2, Text: "风把衬衫吹成了帆，我们沿着暮色走远"}, {Time: 8, Text: "继续走"}}
	draw := func() {
		d, _ := render(cfg, state, cues)
		v.draw(d, state.Position)
	}
	has := func(view objc.ID, key string) bool {
		return send(send(view, "layer"), "animationForKey:", ns(key)) != 0
	}
	frame := func(view objc.ID) rect { return objc.Send[rect](view, objc.RegisterName("frame")) }
	mygo.RunOnMain(func() {
		draw()
		if has(v.lyric, "scroll") || has(v.clip, "transition") {
			t.Error("unexpected motion on initial short line")
		}
		state.Position = 2
		draw()
		if !has(v.lyric, "scroll") || !has(v.clip, "transition") {
			t.Errorf("missing scroll or fade: %+v", frame(v.lyric))
		}
		if frame(v.root).Width != 140 || frame(v.clip).Width != 132 || frame(v.lyric).X >= 0 {
			t.Error("text is not clipped within the preset width")
		}
	})
	// Let AppKit commit the transaction and sample the moving presentation layer.
	time.Sleep(100 * time.Millisecond)
	offset := func() float64 {
		var value float64
		mygo.RunOnMain(func() {
			layer := send(send(v.lyric, "layer"), "presentationLayer")
			x := send(layer, "valueForKeyPath:", ns("transform.translation.x"))
			value = objc.Send[float64](x, objc.RegisterName("doubleValue"))
		})
		return value
	}
	start := offset()
	time.Sleep(800 * time.Millisecond)
	if x := offset(); x <= 0 || x >= start {
		t.Errorf("expected the lyric to move left: %.2f -> %.2f", start, x)
	}
	mygo.RunOnMain(func() {
		send(v.target, "mouseEntered:", objc.ID(0))
		for i, button := range v.buttons {
			f := frame(button)
			if send(v.root, "hitTest:", struct{ X, Y float64 }{f.X + f.Width/2, 10}) != button {
				t.Errorf("bad hit for button %d", i)
				break
			}
		}
		send(v.target, "mouseExited:", objc.ID(0))
		state.Status = "paused"
		draw()
		if has(v.lyric, "scroll") || frame(v.lyric).Width != 132 {
			t.Error("pause did not restore static text")
		}
		state.Status = "playing"
		state.Position = 3
		draw()
		if !has(v.lyric, "scroll") || has(v.clip, "transition") {
			t.Error("resume should only scroll")
		}
		state.Position = 8
		state.Revision++
		draw()
		if has(v.clip, "transition") || has(v.lyric, "scroll") {
			t.Error("seek should snap to short line")
		}
		state.Position = 2
		cfg.Fade, cfg.ScrollLong = false, false
		draw()
		if has(v.lyric, "scroll") || has(v.clip, "transition") || frame(v.lyric).X != 0 {
			t.Error("static mode has motion")
		}
		cfg.Mode = "controls"
		draw()
		if send(v.clip, "isHidden") == 0 || frame(v.root).Width != 104 {
			t.Error("compact mode should hide the text")
		}
	})
}

func TestMotionPreferencesAndTiming(t *testing.T) {
	cfg := domain.MenuBarSettings{Enabled: true, Mode: "lyrics", Width: 200, ScrollLong: true, Fade: true}
	reduced := effectiveSettings(cfg, false, true)
	if reduced.ScrollLong || reduced.Fade || !reduced.Enabled || effectiveSettings(cfg, false, false) != cfg {
		t.Fatal("reduced motion should mask only the motion flags", reduced)
	}
	d := display{scroll: true, start: 3, end: 7}
	if d.scrollDuration(0) != 0 || d.scrollDuration(72) != 2 || d.scrollDuration(400) != 0 {
		t.Fatal("scroll timing should depend on overflow and reading speed")
	}
	d.end = 4
	if d.scrollDuration(28) != 0 {
		t.Fatal("cue too brief for scrolling")
	}
}
