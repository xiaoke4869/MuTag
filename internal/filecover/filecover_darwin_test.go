//go:build darwin && !ios

package filecover

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFinderCoverAndRestore(t *testing.T) {
	// Unicode, spaces and parentheses must reach NSWorkspace unmodified.
	path := filepath.Join(t.TempDir(), "情歌 - en (王翊恩).flac")
	original := []byte("fLaC unchanged audio and metadata")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	before, err := Capture(path)
	if err != nil {
		t.Fatal(err)
	}
	cover := func(c color.RGBA) []byte {
		t.Helper()
		img := image.NewRGBA(image.Rect(0, 0, 64, 64))
		for y := 0; y < 64; y++ {
			for x := 0; x < 64; x++ {
				img.SetRGBA(x, y, c)
			}
		}
		var out bytes.Buffer
		if err := png.Encode(&out, img); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	red, blue := cover(color.RGBA{R: 255, A: 255}), cover(color.RGBA{B: 255, A: 255})
	if err := Sync(path, red); err != nil {
		t.Fatal(err)
	}
	first, err := Capture(path)
	if err != nil {
		t.Fatal(err)
	}
	info := first.Attributes["com.apple.FinderInfo"]
	if len(info) != 32 || binary.BigEndian.Uint16(info[8:10])&0x400 == 0 || len(first.Attributes["com.apple.ResourceFork"]) == 0 {
		t.Fatal("Finder custom icon missing")
	}
	if err := Sync(path, blue); err != nil {
		t.Fatal(err)
	}
	if err := Restore(path, first); err != nil {
		t.Fatal(err)
	}
	got, err := Capture(path)
	if err != nil || !reflect.DeepEqual(got, first) {
		t.Fatal("previous custom icon not restored", err)
	}
	if err := Restore(path, before); err != nil {
		t.Fatal(err)
	}
	got, err = Capture(path)
	if err != nil || !reflect.DeepEqual(got, before) {
		t.Fatal("initial icon attributes not restored", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(original, data) {
		t.Fatal("file contents changed", err)
	}
	if err := Sync(path, []byte("invalid")); err == nil {
		t.Fatal("accepted invalid cover")
	}
}
