package app

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo"
)

// All window references are owned by the UI thread. The mini window has its
// own saved bounds and remains independent of the main window's visibility.
func (s *DesktopService) OpenMiniPlayer(pinned bool) error {
	var err error
	mygo.RunOnMain(func() {
		if s.main == nil || s.main.IsDestroyed() || s.quitting {
			err = errors.New("主窗口不可用")
			return
		}
		if s.mini != nil {
			if s.mini.IsMinimized() {
				s.mini.Restore()
			}
			return
		}
		mini := mygo.NewWindow(mygo.WindowOptions{
			Title: "MuTag · 歌词", URL: "/?mini=1", StateKey: "mini-player",
			Width: 440, Height: 112, MinWidth: 300, MinHeight: 96,
			TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true,
			DisableMaximize: true, DisableFullScreen: true, AlwaysOnTop: pinned,
			Transparent: true, BackgroundColor: "#00000000", Hidden: true,
		})
		s.mini = mini
		// Discard a window whose page never reports ready.
		timer := time.AfterFunc(12*time.Second, func() {
			mygo.RunOnMain(func() {
				if s.mini == mini && !mini.IsVisible() && !mini.IsMinimized() {
					mini.Destroy()
					_ = commandEvent.Emit(s.main, "mini-error")
				}
			})
		})
		mini.OnShow(func() { timer.Stop() })
		mini.OnClosed(func() {
			timer.Stop()
			s.mini = nil
		})
	})
	return err
}

func (s *DesktopService) MiniPlayerReady(ctx context.Context) {
	mygo.RunOnMain(func() { s.showMini(mygo.CallerWindow(ctx)) })
}

func (s *DesktopService) showMini(mini *mygo.Window) {
	if mini == nil || mini != s.mini || mini.IsVisible() || s.quitting {
		return
	}
	enableMiniHover(mini)
	mini.Show()
}

func (s *DesktopService) restoreMain() {
	showMainWindow(s.main)
}

func (s *DesktopService) ShowMainWindow() {
	mygo.RunOnMain(func() {
		if s.main != nil && !s.main.IsDestroyed() && !s.quitting {
			s.restoreMain()
		}
	})
}
