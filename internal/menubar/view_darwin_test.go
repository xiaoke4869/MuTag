//go:build darwin && !ios

package menubar

import (
	"os"
	"slices"
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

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

func TestNativeButtons(t *testing.T) {
	if os.Getenv("MUTAG_TEST_MENUBAR") != "1" {
		t.Skip("set MUTAG_TEST_MENUBAR=1 to exercise AppKit")
	}
	mygo.RunOnMain(func() {
		var events []string
		v := statusView{action: func(action string) { events = append(events, action) }}
		defer v.close()
		d := display{width: 200, text: "测试当前歌词", tip: "MuTag", controls: true, enabled: true, playing: true}
		v.draw(d)
		if v.item == 0 || send(v.root, "window") == 0 {
			t.Error("status item is not attached")
			return
		}
		frame := func(id objc.ID) rect { return objc.Send[rect](id, objc.RegisterName("frame")) }
		if f := frame(v.root); f.Width != 278 || f.Height < 20 {
			t.Errorf("unexpected status view %+v", f)
		}
		for i, b := range v.buttons {
			f := frame(b)
			if f.Width < 20 || f.Height < 20 || send(v.root, "hitTest:", struct{ X, Y float64 }{f.X + f.Width/2, f.Y + f.Height/2}) != b {
				t.Errorf("invalid hit area %d %+v", i, f)
			}
			if i > 0 && send(b, "image") == 0 {
				t.Errorf("missing image %d", i)
			}
			send(b, "performClick:", objc.ID(0))
		}
		if !slices.Equal(events, []string{"now-playing", "prev", "toggle", "next"}) {
			t.Errorf("actions %v", events)
		}
		d.width, d.playing = 0, false
		v.draw(d)
		if frame(v.root).Width != 78 || send(v.buttons[0], "isHidden") == 0 {
			t.Error("compact layout")
		}
		v.draw(display{})
		if v.item != 0 {
			t.Error("status item remained mounted")
		}
		v.draw(d)
	})
}
