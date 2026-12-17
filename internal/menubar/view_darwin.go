//go:build darwin && !ios

package menubar

import (
	"context"
	_ "embed"
	"log"
	"runtime"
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

// White waveform from docs/icon-options/waveform/B-Coral.svg, without the tile.
//
//go:embed menubar-mark.svg
var menuBarMark []byte

// All AppKit objects, including the action targets, live on the main thread.
type statusView struct {
	item, root, target objc.ID
	clip, lyric        objc.ID
	entrance           objc.ID
	buttons            [4]objc.ID
	last               display
	hovered            bool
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

var actions = [...]string{"show-main", "prev", "toggle", "next", "settings", "compact", "quit"}
var targets = map[objc.ID]*statusView{}
var targetClass = sync.OnceValues(func() (objc.Class, error) {
	activate := func(selector, action string, requiresQueue bool) objc.MethodDef {
		return objc.MethodDef{Cmd: objc.RegisterName(selector), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
			if v := targets[self]; v != nil && (!requiresQueue || v.last.enabled) {
				v.action(action)
			}
		}}
	}
	return objc.RegisterClass("MuTagStatusTarget", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: objc.RegisterName("mouseEntered:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
			if v := targets[self]; v != nil {
				v.hover(true)
			}
		}},
		{Cmd: objc.RegisterName("mouseExited:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
			if v := targets[self]; v != nil {
				v.hover(false)
			}
		}},
		{Cmd: objc.RegisterName("activate:"), Fn: func(self objc.ID, _ objc.SEL, sender objc.ID) {
			i := send(sender, "tag")
			if v := targets[self]; v != nil && i < objc.ID(len(actions)) {
				if i >= 1 && i <= 3 && !v.last.enabled {
					return
				}
				v.action(actions[i])
			}
		}},
		activate("activateShowMain:", "show-main", false),
		activate("activatePrev:", "prev", true),
		activate("activateToggle:", "toggle", true),
		activate("activateNext:", "next", true),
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
	// Fully transparent pixels in the status window can pass pointer events
	// through to the menu bar. Keep a uniform hit area across both layouts.
	send(v.root, "setClipsToBounds:", true)
	send(v.root, "setWantsLayer:", true)
	background := send(class("NSColor"), "colorWithWhite:alpha:", 0.5, 0.01)
	send(send(v.root, "layer"), "setBackgroundColor:", send(background, "CGColor"))
	menu := send(class("NSMenu"), "new")
	send(menu, "setAutoenablesItems:", false)
	for i, label := range []string{"打开 MuTag", "上一首", "播放或暂停", "下一首", "设置…", "临时切换精简模式", "退出 MuTag"} {
		if i == 4 || i == 6 {
			send(menu, "addItem:", send(class("NSMenuItem"), "separatorItem"))
		}
		item := send(menu, "addItemWithTitle:action:keyEquivalent:", ns(label), objc.RegisterName("activate:"), ns(""))
		send(item, "setTarget:", v.target)
		send(item, "setTag:", i)
	}
	send(v.root, "setMenu:", menu)
	// Keep a single tracking area on the permanent parent. Moving between
	// buttons, or hiding the lyric, does not leave this area.
	const trackingOptions = 0x01 | 0x80 | 0x200 // entered/exited, active always, visible rect
	area := send(send(class("NSTrackingArea"), "alloc"), "initWithRect:options:owner:userInfo:", rect{}, trackingOptions, v.target, objc.ID(0))
	send(v.root, "addTrackingArea:", area)
	send(area, "release")
	v.clip = send(class("NSView"), "new")
	send(v.clip, "setWantsLayer:", true)
	send(v.clip, "setClipsToBounds:", true)
	send(send(v.clip, "layer"), "setMasksToBounds:", true)
	v.lyric = send(class("NSTextField"), "labelWithString:", ns(""))
	send(v.lyric, "setWantsLayer:", true)
	send(v.lyric, "setFont:", send(class("NSFont"), "menuBarFontOfSize:", 0.0))
	center := 1 // NSTextAlignmentCenter uses the old ABI on Intel Macs.
	if runtime.GOARCH == "amd64" {
		center = 2
	}
	send(v.lyric, "setAlignment:", center)
	send(v.lyric, "setLineBreakMode:", 4) // NSLineBreakByTruncatingTail
	send(v.lyric, "setUsesSingleLineMode:", true)
	send(v.lyric, "setMenu:", menu)
	send(v.clip, "setMenu:", menu)
	send(v.clip, "addSubview:", v.lyric)
	send(v.root, "addSubview:", v.clip)
	send(v.clip, "release")
	for i := range v.buttons {
		action := objc.RegisterName("activateShowMain:")
		if i == 1 {
			action = objc.RegisterName("activatePrev:")
		} else if i == 2 {
			action = objc.RegisterName("activateToggle:")
		} else if i == 3 {
			action = objc.RegisterName("activateNext:")
		}
		b := send(class("NSButton"), "buttonWithTitle:target:action:", ns(""), v.target, action)
		send(b, "setTag:", i)
		send(b, "setBordered:", false)
		send(b, "setFont:", send(class("NSFont"), "menuBarFontOfSize:", 0.0))
		send(b, "setImagePosition:", 1)     // NSImageOnly
		send(b, "setAutoresizingMask:", 16) // NSViewHeightSizable
		send(v.root, "addSubview:", b)
		v.buttons[i] = b
	}
	data := send(class("NSData"), "dataWithBytes:length:", &menuBarMark[0], len(menuBarMark))
	icon := send(send(class("NSImage"), "alloc"), "initWithData:", data)
	if icon != 0 {
		// Preserve the SVG’s white stroke in both menu bar appearances.
		send(icon, "setTemplate:", false)
		send(v.buttons[0], "setImage:", icon)
		send(icon, "release")
	} else {
		setSymbol(v.buttons[0], "waveform", "打开 MuTag", "♫")
	}
	send(v.buttons[0], "setToolTip:", ns("打开 MuTag"))
	send(v.buttons[0], "setAccessibilityLabel:", ns("打开 MuTag"))
	setSymbol(v.buttons[1], "backward.end.fill", "上一首", "⏮")
	setSymbol(v.buttons[3], "forward.end.fill", "下一首", "⏭")
	send(menu, "release")
	send(v.item, "setView:", v.root)
	send(v.root, "release")
	return nil
}

func (v *statusView) close() {
	if v.item == 0 {
		return
	}
	v.stopEntrance()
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
		send(b, "setImagePosition:", 0)
		send(b, "setTitle:", ns(fallback))
	} else {
		send(image, "setTemplate:", true)
		send(image, "setSize:", struct{ Width, Height float64 }{17, 17})
		send(b, "setImagePosition:", 1)
		send(b, "setTitle:", ns(""))
	}
	send(b, "setToolTip:", ns(label))
	send(b, "setAccessibilityLabel:", ns(label))
}

func (v *statusView) hover(inside bool) {
	if v.hovered == inside {
		return
	}
	v.hovered = inside
	if v.last.controls && v.last.text != "" {
		if inside {
			v.stopEntrance()
		}
		v.showContent()
	}
}

func (v *statusView) showContent() {
	d := v.last
	showText := d.text != "" && !(d.controls && v.hovered)
	send(v.clip, "setHidden:", !showText)
	for i, b := range v.buttons {
		send(b, "setHidden:", showText || (i != 0 && !d.controls))
	}
}

func (v *statusView) draw(d display, position float64) {
	if d == (display{}) {
		v.close()
		return
	}
	// A hover only swaps visibility. Never resize the status item under
	// the pointer or share a hit target between the app icon and transport.
	width := d.width
	if width == 0 {
		width = 26
		if d.controls {
			width = 104
		}
	}
	height := objc.Send[float64](send(class("NSStatusBar"), "systemStatusBar"), objc.RegisterName("thickness"))
	if v.item == 0 {
		if err := v.create(float64(width), height); err != nil {
			log.Printf("menu bar: %v", err)
			return
		}
	}
	layout := d.width != v.last.width || d.controls != v.last.controls || v.last == (display{})
	if layout {
		send(v.item, "setLength:", float64(width))
		send(v.root, "setFrameSize:", struct{ Width, Height float64 }{float64(width), height})
		for i, b := range v.buttons {
			const buttonWidth = 24
			groupWidth := buttonWidth * len(v.buttons)
			left := int(float64(width-groupWidth)/2) + i*buttonWidth
			if !d.controls && i == 0 {
				left = 0
				send(b, "setFrame:", rect{Width: float64(width), Height: height})
				continue
			}
			send(b, "setFrame:", rect{X: float64(left), Width: buttonWidth, Height: height})
		}
	}
	v.drawLyric(d, position, height)
	if !d.controls && (d.tip != v.last.tip || v.last.controls) {
		send(v.lyric, "setToolTip:", ns(d.tip))
	} else if d.controls && !v.last.controls {
		send(v.lyric, "setToolTip:", objc.ID(0))
	}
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
	visibilityChanged := layout || (d.text == "") != (v.last.text == "")
	v.last = d
	if visibilityChanged {
		v.showContent()
	}
}

func effectiveSettings(cfg domain.MenuBarSettings, compact, reduced bool) domain.MenuBarSettings {
	if reduced {
		cfg.ScrollLong, cfg.Fade, cfg.Animation = false, false, "none"
	}
	if compact {
		if cfg.Mode == "controls" {
			cfg.Mode = "both"
		} else {
			cfg.Mode = "controls"
		}
	}
	return cfg
}

func Install(set *settings.SettingsService, editor *tags.TagsService, state func() domain.PlayerState, action func(string)) func() {
	ctx, cancel := context.WithCancel(context.Background())
	var compact, reduced atomic.Bool
	reduced.Store(mygo.Theme.Preferences().ReduceMotion)
	v := &statusView{}
	c := &controller{
		state: state,
		config: func() domain.MenuBarSettings {
			return effectiveSettings(set.Get().MenuBar, compact.Load(), reduced.Load())
		},
		wake: make(chan struct{}, 1),
		load: func(ctx context.Context, id string) []lyrics.Cue {
			tag, source, err := tags.PlaybackLyrics(ctx, editor, id)
			if err != nil || ctx.Err() != nil {
				return nil
			}
			return lyrics.Playback(tag.Embedded, tag.Sidecar, source)
		},
		draw: func(d display, position float64) {
			mygo.RunOnMain(func() {
				if ctx.Err() == nil {
					v.draw(d, position)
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
	offTheme := mygo.Theme.OnUpdated(func() {
		reduced.Store(mygo.Theme.Preferences().ReduceMotion)
		c.update()
	})
	mygo.App.OnQuit(func() { offTheme(); cancel(); v.close() })
	go c.run(ctx)
	return c.update
}
