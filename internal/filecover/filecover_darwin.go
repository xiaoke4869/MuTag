//go:build darwin && !ios

package filecover

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"runtime"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"golang.org/x/image/draw"
	"golang.org/x/sys/unix"
)

var appkit = sync.OnceValues(func() (uintptr, error) {
	return purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
})

// Capture retains the exact pre-existing icon, including a user's own icon.
func Capture(path string) (*Snapshot, error) {
	s := &Snapshot{Attributes: map[string][]byte{}}
	for _, name := range []string{"com.apple.FinderInfo", "com.apple.ResourceFork"} {
		n, err := unix.Getxattr(path, name, nil)
		if errors.Is(err, unix.ENOATTR) || errors.Is(err, unix.ENOTSUP) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if n > 16<<20 {
			return nil, fmt.Errorf("文件图标资源超过 16 MB")
		}
		data := make([]byte, n)
		n, err = unix.Getxattr(path, name, data)
		if err != nil {
			return nil, err
		}
		s.Attributes[name] = data[:n]
	}
	return s, nil
}

// Sync sets a Finder custom icon because its FLAC thumbnailer may ignore PICTURE.
// This does not change the audio file's data fork or its embedded metadata.
func Sync(path string, data []byte) error {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 32<<20 {
		return fmt.Errorf("文件列表封面不是有效图片或尺寸超过 3200 万像素")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("无法解码文件列表封面: %w", err)
	}
	b := src.Bounds()
	if b.Empty() {
		return fmt.Errorf("封面尺寸为空")
	}
	w, h := b.Dx(), b.Dy()
	if w > 512 || h > 512 {
		if w >= h {
			h, w = max(1, h*512/w), 512
		} else {
			w, h = max(1, w*512/h), 512
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return err
	}
	if _, err := appkit(); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	ns := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), strings.ReplaceAll(path, "\x00", ""))
	payload := out.Bytes()
	nsdata := objc.ID(objc.GetClass("NSData")).Send(objc.RegisterName("dataWithBytes:length:"), &payload[0], len(payload))
	img := objc.ID(objc.GetClass("NSImage")).Send(objc.RegisterName("alloc")).Send(objc.RegisterName("initWithData:"), nsdata)
	if img == 0 {
		return fmt.Errorf("macOS 无法读取封面")
	}
	defer img.Send(objc.RegisterName("release"))
	workspace := objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace"))
	if !objc.Send[bool](workspace, objc.RegisterName("setIcon:forFile:options:"), img, ns, uintptr(0)) {
		return fmt.Errorf("macOS 无法设置文件封面")
	}
	workspace.Send(objc.RegisterName("noteFileSystemChanged:"), ns)
	return nil
}

func Restore(path string, s *Snapshot) error {
	if s == nil {
		return nil
	}
	for _, name := range []string{"com.apple.ResourceFork", "com.apple.FinderInfo"} {
		var err error
		if data, ok := s.Attributes[name]; ok {
			err = unix.Setxattr(path, name, data, 0)
		} else {
			err = unix.Removexattr(path, name)
		}
		if err != nil && !errors.Is(err, unix.ENOATTR) {
			return err
		}
	}
	Notify(path)
	return nil
}

// Notify never resets the global thumbnail cache.
func Notify(path string) {
	if _, err := appkit(); err != nil {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	ns := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), strings.ReplaceAll(path, "\x00", ""))
	objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace")).Send(objc.RegisterName("noteFileSystemChanged:"), ns)
}
