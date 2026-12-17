package app

import (
	"runtime"

	"github.com/egoist/mygo"

	"mutag/internal/settings"
)

var commandEvent = mygo.NewEvent[string]("command")

// DesktopService keeps the main window's close guard on the UI thread.
type DesktopService struct {
	dirty, prompting, quitting bool
	main, mini                 *mygo.Window
}

func (s *DesktopService) SetDrafts(dirty bool) {
	mygo.RunOnMain(func() { s.dirty = dirty })
}

func showMainWindow(win *mygo.Window) {
	mygo.App.Focus()
	if win.IsMinimized() {
		win.Restore()
	}
	win.Show()
}

func (s *DesktopService) install(win *mygo.Window, set *settings.SettingsService) {
	// MyGo also calls OnClose during Quit. A canceled quit must leave the
	// next ordinary close free to hide the window again.
	s.main = win
	win.OnClosed(func() {
		if s.mini != nil {
			s.mini.Destroy()
		}
	})
	var ending bool
	offBeforeQuit := mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		s.quitting, ending = true, e.SessionEnding
	})
	offCanceled := mygo.App.OnQuitCanceled(func() { s.quitting = false })
	win.OnClosed(offBeforeQuit)
	win.OnClosed(offCanceled)
	win.OnClose(func(e *mygo.CloseEvent) {
		if ending {
			return
		}
		if s.prompting {
			e.PreventDefault()
			return
		}
		if runtime.GOOS == "darwin" && !s.quitting {
			cfg := set.Get().MenuBar
			if cfg.Enabled && cfg.KeepRunning {
				e.PreventDefault()
				win.Hide()
				return
			}
		}
		if !s.dirty {
			return
		}
		e.PreventDefault()
		s.prompting = true
		// The sheet needs a visible parent. Save the intent before MyGo
		// fires OnQuitCanceled while the user decides.
		quit := s.quitting
		if runtime.GOOS == "darwin" || s.mini != nil {
			s.restoreMain()
		}
		go func() {
			answer, err := mygo.Dialog.Message(mygo.MessageOptions{
				Parent: win, Title: "MuTag", Message: "放弃尚未写入的标签草稿？",
				Detail: "关闭窗口后，未写入的修改将丢失。", Buttons: []string{"继续编辑", "放弃并关闭"},
				CancelButton: 0, DestructiveButtons: []int{1},
			})
			mygo.RunOnMain(func() {
				s.prompting = false
				if err == nil && answer.Button == 1 && !win.IsDestroyed() {
					s.dirty = false
					if quit {
						mygo.App.Quit()
					} else {
						win.Close()
					}
				}
			})
		}()
	})
	if runtime.GOOS != "darwin" {
		return
	}
	offActivate := mygo.App.OnActivate(func(visible bool) {
		if !visible && !s.quitting && !win.IsDestroyed() {
			showMainWindow(win)
		}
	})
	win.OnClosed(offActivate)
	cmd := func(label, key, action string) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: key, Click: func(_ *mygo.MenuItem, focused *mygo.Window) {
			if focused != nil && focused == s.mini {
				s.restoreMain()
			} else if focused != win {
				return
			}

			_ = commandEvent.Emit(win, action)
		}}
	}
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: "MuTag", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout}, cmd("设置…", "Cmd+,", "settings"), {Type: mygo.MenuItemSeparator},
			{Role: mygo.RoleServices}, {Type: mygo.MenuItemSeparator},
			{Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide},
			{Type: mygo.MenuItemSeparator}, {Role: mygo.RoleQuit},
		}},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			cmd("添加音乐目录…", "Cmd+O", "scan"), cmd("保存并替换", "Cmd+S", "save"),
			cmd("撤销上次标签写入", "Cmd+Shift+U", "undo"), {Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "显示", Submenu: []*mygo.MenuItem{
			cmd("全部歌曲", "Cmd+1", "songs"), cmd("专辑", "Cmd+2", "albums"), cmd("艺术家", "Cmd+3", "artists"),
			cmd("下载管理", "", "downloads"), {Type: mygo.MenuItemSeparator},
			cmd("搜索曲库", "Cmd+K", "search"), cmd("切换侧栏", "Cmd+Ctrl+S", "sidebar"),
			cmd("编辑标签", "Cmd+I", "inspector"), cmd("播放队列", "", "queue"), {Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
	}))
}
