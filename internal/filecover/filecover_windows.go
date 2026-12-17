package filecover

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var shellNotify = windows.NewLazySystemDLL("shell32.dll").NewProc("SHChangeNotify")

func Capture(string) (*Snapshot, error) { return &Snapshot{}, nil }
func Sync(path string, _ []byte) error  { return notify(path) }
func Restore(path string, s *Snapshot) error {
	if s == nil {
		return nil
	}
	return notify(path)
}

// Notify invalidates this file's Shell item after its embedded cover changes.
// Rendering remains the responsibility of the installed thumbnail provider.
func Notify(path string) {
	_ = notify(path)
}

func notify(path string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	if err := shellNotify.Find(); err != nil {
		return err
	}
	const shcneUpdateitem = 0x00002000
	const shcnfPathw = 0x0005
	shellNotify.Call(shcneUpdateitem, shcnfPathw, uintptr(unsafe.Pointer(name)), 0)
	runtime.KeepAlive(name)
	return nil
}
