//go:build (!darwin && !windows) || ios

package filecover

func Capture(string) (*Snapshot, error) { return &Snapshot{}, nil }
func Sync(string, []byte) error         { return nil }
func Restore(string, *Snapshot) error   { return nil }
func Notify(string)                     {}
