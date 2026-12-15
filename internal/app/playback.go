package app

import (
	"context"
	"log"
	"time"

	"github.com/egoist/mygo"

	"mutag/internal/menubar"
	"mutag/internal/player"
)

type playbackCommand struct {
	action   string
	position time.Duration
}

// Both AppKit and the system media controls call back on the UI thread.
// Only enqueue there: opening a file must not block the next mouse event.
func (a *App) installPlayback(win *mygo.Window) func() {
	ctx, cancel := context.WithCancel(context.Background())
	commands := make(chan playbackCommand, 32)
	enqueue := func(cmd playbackCommand) {
		select {
		case commands <- cmd:
		default:
			log.Printf("playback busy: %s", cmd.action)
		}
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case cmd := <-commands:
				if err := cmd.execute(ctx, a.Player); err != nil {
					log.Printf("playback %s: %v", cmd.action, err)
				}
			}
		}
	}()
	off := mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, pos time.Duration) {
		action := map[mygo.MediaCommand]string{
			mygo.MediaPlay: "resume", mygo.MediaPause: "pause", mygo.MediaStop: "stop",
			mygo.MediaSeek: "seek", mygo.MediaNext: "next", mygo.MediaPrevious: "prev",
		}[cmd]
		if action != "" {
			enqueue(playbackCommand{action, pos})
		}
	})
	mygo.App.OnQuit(func() { off(); cancel() })
	return menubar.Install(a.Settings, a.Tags, a.Player.State, func(action string) {
		switch action {
		case "quit":
			mygo.App.Quit()
		case "now-playing", "settings":
			if win.IsDestroyed() {
				return
			}
			mygo.App.Focus()
			if win.IsMinimized() {
				win.Restore()
			}
			win.Show()
			_ = commandEvent.Emit(win, action)
		default:
			enqueue(playbackCommand{action: action})
		}
	})
}

func (cmd playbackCommand) execute(ctx context.Context, p *player.PlayerService) error {
	switch cmd.action {
	case "toggle":
		return p.Toggle(ctx)
	case "resume":
		return p.Resume(ctx)
	case "pause":
		return p.Pause(ctx)
	case "stop":
		return p.Stop(ctx)
	case "seek":
		return p.Seek(ctx, cmd.position.Seconds())
	case "prev":
		_, err := p.Prev(ctx)
		return err
	case "next":
		_, err := p.Next(ctx)
		return err
	}
	return nil
}
