//go:build darwin && !ios

package menubar

import (
	"context"
	"log"
	"strings"
	"structs"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"

	"mutag/internal/domain"
	"mutag/internal/lyrics"
	"mutag/internal/settings"
	"mutag/internal/tags"
)

// All AppKit objects, including the action targets, live on the main thread.
type statusView struct {
	item, root, target objc.ID
	buttons            [4]objc.ID
	last               display
	action             func(string)
}

type rect struct {
	_                   structs.HostLayout
	X, Y, Width, Height float64
}

func send(id objc.ID, selector string, args ...any) objc.ID {
	return id.Send(objc.RegisterName(selector), args...)
}

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
func ns(value string) objc.ID {
	return send(class("NSString"), "stringWithUTF8String:", strings.ReplaceAll(value, "\x00", ""))
}

var actions = [...]string{"now-playing", "prev", "toggle", "next", "settings", "compact", "quit"}
var targets = map[objc.ID]*statusView{}
var targetClass = sync.OnceValues(func() (objc.Class, error) {
	return objc.RegisterClass("MuTagStatusTarget", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: objc.RegisterName("activate:"), Fn: func(self objc.ID, _ objc.SEL, sender objc.ID) {
			i := send(sender, "tag")
			if v := targets[self]; v != nil && i < objc.ID(len(actions)) {
				if i >= 1 && i <= 3 && !v.last.enabled {
					return
				}
				v.action(actions[i])
			}
		}},
	})
})

func (v *statusView) create(width, height float64) error {
	target, err := targetClass()
	if err != nil {
		return err
	}
	v.target = send(objc.ID(target), "new")
	targets[v.target] = v
	bar := send(class("NSStatusBar"), "systemStatusBar")
	v.item = send(send(bar, "statusItemWithLength:", width), "retain")
	send(v.item, "setAutosaveName:", ns("MuTagPlayer"))
	v.root = send(send(class("NSView"), "alloc"), "initWithFrame:", rect{Width: width, Height: height})
	menu := send(class("NSMenu"), "new")
	send(menu, "setAutoenablesItems:", false)
	for i, label := range []string{"打开播放器", "上一首", "播放或暂停", "下一首", "设置…", "临时切换精简模式", "退出 MuTag"} {
		if i == 4 || i == 6 {
			send(menu, "addItem:", send(class("NSMenuItem"), "separatorItem"))
		}
		item := send(menu, "addItemWithTitle:action:keyEquivalent:", ns(label), objc.RegisterName("activate:"), ns(""))
		send(item, "setTarget:", v.target)
		send(item, "setTag:", i)
	}
	send(v.root, "setMenu:", menu)
	for i := range v.buttons {
		b := send(class("NSButton"), "buttonWithTitle:target:action:", ns(""), v.target, objc.RegisterName("activate:"))
		send(b, "setTag:", i)
		send(b, "setBordered:", false)
		send(b, "setFont:", send(class("NSFont"), "menuBarFontOfSize:", 0.0))
		send(b, "setMenu:", menu)
		send(b, "setShowsBorderOnlyWhileMouseInside:", true)
		send(b, "setAutoresizingMask:", 16) // NSViewHeightSizable
		send(v.root, "addSubview:", b)
		v.buttons[i] = b
	}
	send(menu, "release")
	send(send(v.buttons[0], "cell"), "setLineBreakMode:", 4) // NSLineBreakByTruncatingTail
	send(v.item, "setView:", v.root)
	send(v.root, "release")
	return nil
}

func (v *statusView) close() {
	if v.item == 0 {
		return
	}
	delete(targets, v.target)
	send(send(class("NSStatusBar"), "systemStatusBar"), "removeStatusItem:", v.item)
	send(v.item, "release")
	send(v.target, "release")
	*v = statusView{action: v.action}
}

func setSymbol(b objc.ID, name, label, fallback string) {
	var image objc.ID
	sel := objc.RegisterName("imageWithSystemSymbolName:accessibilityDescription:")
	if send(class("NSImage"), "respondsToSelector:", sel) != 0 {
		image = class("NSImage").Send(sel, ns(name), ns(label))
	}
	send(b, "setImage:", image)
	if image == 0 {
		send(b, "setTitle:", ns(fallback))
	} else {
		send(b, "setTitle:", ns(""))
	}
	send(b, "setToolTip:", ns(label))
	send(b, "setAccessibilityLabel:", ns(label))
}

func (v *statusView) draw(d display) {
	if d == (display{}) {
		v.close()
		return
	}
	const size = 26.0
	width := float64(d.width)
	if d.controls {
		width += 3 * size
	}
	width = max(width, size)
	height := objc.Send[float64](send(class("NSStatusBar"), "systemStatusBar"), objc.RegisterName("thickness"))
	if v.item == 0 {
		if err := v.create(width, height); err != nil {
			log.Printf("menu bar: %v", err)
			return
		}
	}
	if d.width != v.last.width || d.controls != v.last.controls || v.last == (display{}) {
		send(v.item, "setLength:", width)
		send(v.root, "setFrameSize:", struct{ Width, Height float64 }{width, height})
		label := v.buttons[0]
		send(label, "setHidden:", d.width == 0 && d.controls)
		send(label, "setFrame:", rect{Width: max(size, float64(d.width)), Height: height})
		if d.width == 0 {
			setSymbol(label, "music.note", "打开 MuTag", "♫")
		} else {
			send(label, "setImage:", objc.ID(0))
		}
		for i, b := range v.buttons[1:] {
			send(b, "setHidden:", !d.controls)

			send(b, "setFrame:", rect{X: float64(d.width) + float64(i)*size, Width: size, Height: height})
		}
		setSymbol(v.buttons[1], "backward.end.fill", "上一首", "⏮")
		setSymbol(v.buttons[3], "forward.end.fill", "下一首", "⏭")
	}
	if d.text != v.last.text && d.width != 0 {
		send(v.buttons[0], "setTitle:", ns(d.text))
		send(v.buttons[0], "setAccessibilityLabel:", ns("打开播放器，"+d.text))
	}
	send(v.buttons[0], "setToolTip:", ns(d.tip))
	if d.enabled != v.last.enabled || v.last == (display{}) {
		menu := send(v.root, "menu")
		for i, b := range v.buttons[1:] {
			send(b, "setEnabled:", d.enabled)
			send(send(menu, "itemWithTag:", i+1), "setEnabled:", d.enabled)
		}
	}
	if d.playing != v.last.playing || v.last == (display{}) {
		if d.playing {
			setSymbol(v.buttons[2], "pause.fill", "暂停", "Ⅱ")
		} else {
			setSymbol(v.buttons[2], "play.fill", "播放", "▶")
		}
	}
	v.last = d
}

func Install(set *settings.SettingsService, editor *tags.TagsService, state func() domain.PlayerState, action func(string)) func() {
	ctx, cancel := context.WithCancel(context.Background())
	var compact atomic.Bool
	v := &statusView{}
	c := &controller{
		state: state, config: func() domain.MenuBarSettings {
			cfg := set.Get().MenuBar
			if compact.Load() {
				if cfg.Mode == "controls" {
					cfg.Mode = "both"
				} else {
					cfg.Mode = "controls"
				}
			}
			return cfg
		},
		wake: make(chan struct{}, 1),
		load: func(ctx context.Context, id string) []lyrics.Cue {
			tag, source, err := tags.PlaybackLyrics(ctx, editor, id)
			if err != nil || ctx.Err() != nil {
				return nil
			}
			return lyrics.Playback(tag.Embedded, tag.Sidecar, source)
		},
		draw: func(d display) {
			mygo.RunOnMain(func() {
				if ctx.Err() == nil {
					v.draw(d)
				}
			})
		},
	}
	v.action = func(name string) {
		if name == "compact" {
			compact.Store(!compact.Load())
			c.update()
			return
		}
		action(name)
	}
	settings.OnMenuChange(set, func() { compact.Store(false); c.update() })
	tags.OnLyrics(editor, c.edited)
	mygo.App.OnQuit(func() { cancel(); v.close() })
	go c.run(ctx)
	return c.update
}
