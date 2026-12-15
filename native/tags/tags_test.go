package tagsnative

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"os"
	"testing"
)

func testWAV(t *testing.T) string {
	t.Helper()

	file, err := os.CreateTemp(t.TempDir(), "mygo-tags-*.wav")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	const (
		sampleRate = 8000
		channels   = 1
		bits       = 16
		seconds    = 1
	)
	dataLen := sampleRate * channels * (bits / 8) * seconds
	byteRate := sampleRate * channels * (bits / 8)
	blockAlign := channels * (bits / 8)

	var header bytes.Buffer
	header.WriteString("RIFF")
	binary.Write(&header, binary.LittleEndian, uint32(36+dataLen))
	header.WriteString("WAVEfmt ")
	binary.Write(&header, binary.LittleEndian, uint32(16))
	binary.Write(&header, binary.LittleEndian, uint16(1))
	binary.Write(&header, binary.LittleEndian, uint16(channels))
	binary.Write(&header, binary.LittleEndian, uint32(sampleRate))
	binary.Write(&header, binary.LittleEndian, uint32(byteRate))
	binary.Write(&header, binary.LittleEndian, uint16(blockAlign))
	binary.Write(&header, binary.LittleEndian, uint16(bits))
	header.WriteString("data")
	binary.Write(&header, binary.LittleEndian, uint32(dataLen))

	if _, err := file.Write(header.Bytes()); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(make([]byte, dataLen)); err != nil {
		t.Fatal(err)
	}
	return file.Name()
}

func TestReadWriteSnapshotRestore(t *testing.T) {
	if err := Available(); err != nil {
		t.Skipf("native tag library unavailable: %v", err)
	}

	path := testWAV(t)
	written, err := Write(path, Patch{
		Fields: map[string]string{
			"title":       "Before",
			"artist":      "Test Artist",
			"album":       "Test Album",
			"albumArtist": "Album Artist",
			"trackNo":     "2",
			"discNo":      "1",
			"year":        "2026",
		},
		Lyrics:       "[00:01.23]第一行\n\n[00:03.00]最后一行",
		Overwrite:    true,
		WriteSidecar: true,
		ID3Version:   "2.3",
	})
	if err != nil {
		t.Fatal(err)
	}
	if written.Duration != 1 || written.Lyrics != "[00:01.23]第一行\n\n[00:03.00]最后一行" || written.Title != "Before" || written.TrackNo != 2 || written.Year != 2026 {
		t.Fatalf("unexpected written tags: %+v", written)
	}
	if _, err := os.Stat(path[:len(path)-len(".wav")] + ".lrc"); err != nil {
		t.Fatalf("lyrics sidecar missing: %v", err)
	}

	snapshot, err := Snapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot == "" {
		t.Fatal("empty snapshot")
	}

	if _, err := Write(path, Patch{
		Fields:     map[string]string{"title": "After", "artist": "Other", "album": "", "year": "", "trackNo": "", "discNo": ""},
		Overwrite:  true,
		ID3Version: "2.3",
	}); err != nil {
		t.Fatal(err)
	}
	if current, err := Read(path); err != nil || current.Title != "After" || current.Album != "" || current.Year != 0 || current.TrackNo != 0 || current.DiscNo != 0 {
		t.Fatalf("expected overwritten title, got %+v, %v", current, err)
	}

	restored, err := Restore(path, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Lyrics != written.Lyrics || restored.Title != "Before" || restored.Artist != "Test Artist" {
		t.Fatalf("unexpected restored tags: %+v", restored)
	}
}

func TestCover(t *testing.T) {
	if err := Available(); err != nil {
		t.Skipf("native tag library unavailable: %v", err)
	}
	path := testWAV(t)
	if url, err := Cover(path); err != nil || url != "" {
		t.Fatalf("unexpected artwork on new file: %q, %v", url, err)
	}
	data, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAFgAI/ScLttAAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".png", data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(path, Patch{Fields: map[string]string{}, CoverFile: path + ".png", Overwrite: true}); err != nil {
		t.Fatal(err)
	}
	if url, err := Cover(path); err != nil || url != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(data) {
		t.Fatalf("unexpected embedded cover: %q, %v", url, err)
	}
}
