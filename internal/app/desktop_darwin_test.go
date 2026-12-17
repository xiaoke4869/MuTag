//go:build darwin && !ios

package app

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"

	"mutag/internal/settings"
)

func TestMain(m *testing.M) {
	os.Exit(apptest.Run(m))
}

func TestMenuBarCloseAndQuit(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	set := settings.New(dir)
	cfg := set.Get()
	cfg.MenuBar.Enabled = true
	cfg.MenuBar.KeepRunning = true
	if err := set.Save(cfg); err != nil {
		t.Fatal(err)
	}
	set = settings.New(dir)
	var desktop DesktopService
	win := mygo.NewWindow(mygo.WindowOptions{Title: "MuTag"})
	defer win.Destroy()
	desktop.install(win, set)
	desktop.SetDrafts(true)
	hide := func() {
		t.Helper()
		win.Close()
		if win.IsVisible() || win.IsDestroyed() {
			t.Fatal("close should hide the same window with its drafts intact")
		}
	}
	hide()
	if len(apptest.Dialogs()) != 0 {
		t.Fatal("hiding the window prompted to discard edits")
	}
	showMainWindow(win)
	if !win.IsVisible() {
		t.Fatal("failed to restore hidden window")
	}
	hide()

	// Keep the fake event loop alive after a successful quit closes the window.
	closed := make(chan struct{}, 1)
	defer mygo.App.OnWillQuit(func(e *mygo.QuitEvent) {
		e.PreventDefault()
		closed <- struct{}{}
	})()
	apptest.AnswerMessage(mygo.MessageResult{Button: 0})
	mygo.App.Quit()
	for deadline := time.Now().Add(3 * time.Second); ; {
		var ready bool
		mygo.RunOnMain(func() { ready = win.IsVisible() && !desktop.prompting && desktop.dirty })
		if ready && len(apptest.Dialogs()) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("canceling quit did not restore the draft")
		}
		time.Sleep(time.Millisecond)
	}
	hide()
	apptest.AnswerMessage(mygo.MessageResult{Button: 1})
	mygo.App.Quit()
	select {
	case <-closed:
		if !win.IsDestroyed() || len(apptest.Dialogs()) != 2 {
			t.Fatal("confirmed quit must close once without prompting twice")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("confirmed quit was intercepted by hide-on-close")
	}
}

func TestCloseRequiresBothMenuOptions(t *testing.T) {
	set := settings.New(t.TempDir())
	cfg := set.Get()
	if cfg.MenuBar.KeepRunning {
		t.Fatal("background mode should be opt-in")
	}
	for _, enabled := range []bool{true, false} {
		cfg.MenuBar.Enabled, cfg.MenuBar.KeepRunning = enabled, !enabled
		if err := set.Save(cfg); err != nil {
			t.Fatal(err)
		}
		var desktop DesktopService
		win := mygo.NewWindow(mygo.WindowOptions{Title: "MuTag"})
		desktop.install(win, set)
		win.Close()
		if !win.IsDestroyed() {
			t.Fatal("unexpected background mode", cfg.MenuBar)
		}
	}
}
