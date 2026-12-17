//go:build darwin && !ios

package app

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"

	"mutag/internal/settings"
)

func TestMiniPlayerLifecycle(t *testing.T) {
	apptest.Reset()
	var desktop DesktopService
	main := mygo.NewWindow(mygo.WindowOptions{Width: 1080, Height: 720})
	defer main.Destroy()
	desktop.install(main, settings.New(t.TempDir()))
	bounds := main.Bounds()
	open := func() *mygo.Window {
		t.Helper()
		if err := desktop.OpenMiniPlayer(true); err != nil {
			t.Fatal(err)
		}
		windows := mygo.Windows()
		if len(windows) != 2 {
			t.Fatalf("got %d windows", len(windows))
		}
		return windows[1]
	}
	mini := open()
	if open() != mini || !main.IsVisible() || mini.IsVisible() {
		t.Fatal("keep main visible until the single mini player is ready")
	}
	mygo.RunOnMain(func() { desktop.showMini(mini) })
	if !main.IsVisible() || !mini.IsVisible() || !mini.IsAlwaysOnTop() || main.IsAlwaysOnTop() {
		t.Fatal("window visibility or pin isolation failed")
	}
	mini.SetSize(414, 162)
	mini.Minimize()
	if !mini.IsMinimized() || !main.IsVisible() {
		t.Fatal("minimizing mini should leave main visible")
	}
	mini.Restore()
	main.Minimize()
	if !main.IsMinimized() || !mini.IsVisible() {
		t.Fatal("minimizing main should leave mini visible")
	}
	main.Restore()
	mygo.RunOnMain(desktop.restoreMain)
	if !main.IsVisible() || !mini.IsVisible() {
		t.Fatal("showing main should preserve the mini player")
	}
	mini.Close()
	if !main.IsVisible() || main.Bounds() != bounds || !mini.IsDestroyed() {
		t.Fatal("closing mini should preserve the main window")
	}
	next := open()
	mygo.RunOnMain(func() { desktop.showMini(mini) })
	if !main.IsVisible() || next.IsVisible() {
		t.Fatal("stale ready notification changed window visibility")
	}
	mygo.RunOnMain(func() { desktop.showMini(next); desktop.restoreMain() })
	if !main.IsVisible() || !next.IsVisible() || next.IsDestroyed() {
		t.Fatal("show main should preserve the mini player")
	}
	next.Close()
	main.Destroy()
	if desktop.OpenMiniPlayer(false) == nil {
		t.Fatal("orphan window created after closing main")
	}
}
