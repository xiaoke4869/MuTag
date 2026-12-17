//go:build darwin && !ios

package app

import (
	"log"
	"structs"
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

var miniHoverEvent = mygo.NewEvent[bool]("mini-hover")

type miniHoverTarget struct {
	window  *mygo.Window
	hovered bool
}

// AppKit owns these callbacks and all access stays on the UI thread.
var miniHoverTargets = map[objc.ID]*miniHoverTarget{}
var miniHoverClass = sync.OnceValues(func() (objc.Class, error) {
	hover := func(value bool) func(objc.ID, objc.SEL, objc.ID) {
		return func(self objc.ID, _ objc.SEL, _ objc.ID) {
			if target := miniHoverTargets[self]; target != nil && target.hovered != value {
				target.hovered = value
				_ = miniHoverEvent.Emit(target.window, value)
			}
		}
	}
	return objc.RegisterClass("MuTagMiniHoverTarget", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: objc.RegisterName("mouseEntered:"), Fn: hover(true)},
		{Cmd: objc.RegisterName("mouseMoved:"), Fn: hover(true)},
		{Cmd: objc.RegisterName("mouseExited:"), Fn: hover(false)},
	})
})

func enableMiniHover(window *mygo.Window) {
	view := objc.ID(window.Page().NativeHandle())
	// The fake desktop uses small integer IDs instead of native pointers.
	if view < 4096 {
		return
	}
	class, err := miniHoverClass()
	if err != nil {
		log.Printf("mini player hover: %v", err)
		return
	}
	send := func(id objc.ID, name string, args ...any) objc.ID {
		return id.Send(objc.RegisterName(name), args...)
	}
	target := send(objc.ID(class), "new")
	miniHoverTargets[target] = &miniHoverTarget{window: window}
	type rect struct {
		_                   structs.HostLayout
		X, Y, Width, Height float64
	}
	// ActiveAlways is essential: WKWebView's normal hover tracking can require
	// a key window. InVisibleRect also follows subsequent window resizes.
	const options = 0x01 | 0x02 | 0x80 | 0x200
	area := send(send(objc.ID(objc.GetClass("NSTrackingArea")), "alloc"),
		"initWithRect:options:owner:userInfo:", rect{}, options, target, objc.ID(0))
	send(view, "addTrackingArea:", area)
	send(objc.ID(window.NativeHandle()), "setAcceptsMouseMovedEvents:", true)
	window.OnClosed(func() {
		delete(miniHoverTargets, target)
		// The view removes its tracking areas when destroyed. Do not dereference
		// its borrowed handle after MyGo has closed the native window.
		send(area, "release")
		send(target, "release")
	})
}
