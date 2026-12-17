package tagsnative

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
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

func TestMP3LyricFrames(t *testing.T) {
	if err := Available(); err != nil {
		t.Skip(err)
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip(err)
	}
	for _, version := range []string{"2.3", "2.4"} {
		t.Run(version, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "lyrics.mp3")
			if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=2", path).CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			check := func(want string, timed bool) {
				t.Helper()
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				wantSync := 0
				if timed {
					wantSync = 1
				}
				if bytes.Count(raw, []byte("USLT")) != 1 || bytes.Count(raw, []byte("SYLT")) != wantSync {
					t.Fatal("missing, stale or duplicate lyrics")
				}
				if timed && !bytes.Contains(raw, []byte("und\x02\x01")) {
					t.Fatal("expected milliseconds and lyric content")
				}
				if got, err := Read(path); err != nil || got.Lyrics != want || got.Year != 2026 || got.TrackNo != 3 {
					t.Fatalf("read back %+v, %v", got, err)
				}
			}
			write := func(p Patch) {
				t.Helper()
				if p.Fields == nil {
					p.Fields = map[string]string{}
				}
				p.ID3Version = version
				if _, err := Write(path, p); err != nil {
					t.Fatal(err)
				}
			}
			first := "[00:00.15]第一行\n[00:01.00]second"
			write(Patch{Fields: map[string]string{"year": "2026", "trackNo": "3"}, Lyrics: first})
			check(first, true)
			write(Patch{Lyrics: "skipped"})
			write(Patch{Fields: map[string]string{"title": "edited"}, Overwrite: true})
			check(first, true)
			snapshot, err := Snapshot(path)
			if err != nil {
				t.Fatal(err)
			}
			write(Patch{Lyrics: "[00:01.10]new", Overwrite: true})
			check("[00:01.10]new", true)
			write(Patch{Lyrics: "plain", Overwrite: true})
			check("plain", false)
			if _, err := Restore(path, snapshot); err != nil {
				t.Fatal(err)
			}
			check(first, true)
		})
	}
}

// Use an independent reader to verify the portable file contains the picture,
// even when a player or file manager has its own artwork cache.
func TestEmbeddedCoverWithFFmpeg(t *testing.T) {
	if err := Available(); err != nil {
		t.Skip(err)
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip(err)
	}
	cover, err := os.ReadFile("../../public/afterglow.jpg")
	if err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{"mp3", "flac", "m4a", "wav", "ogg"} {
		t.Run(ext, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "artwork."+ext)
			if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=1", path).CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			if _, err := Write(path, Patch{Fields: map[string]string{}, CoverFile: "../../public/afterglow.jpg", Overwrite: true}); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("ffmpeg", "-loglevel", "error", "-i", path, "-map", "0:v:0", "-c:v", "copy", "-f", "image2pipe", "-")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			got, err := cmd.Output()
			if err != nil || !bytes.Equal(got, cover) {
				t.Fatalf("independent artwork read failed: %v %s", err, stderr.String())
			}
			// A cover-only batch request still writes with fill-empty enabled.
			if _, err := Write(path, Patch{Fields: map[string]string{}, RewriteCover: true}); err != nil {
				t.Fatal(err)
			}
			got, err = exec.Command("ffmpeg", "-loglevel", "error", "-i", path, "-map", "0:v:0", "-c:v", "copy", "-f", "image2pipe", "-").Output()
			if err != nil || !bytes.Equal(got, cover) {
				t.Fatal("rewriting existing artwork changed the image", err)
			}
			replacement, err := os.ReadFile("../../resources/icon.png")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Write(path, Patch{Fields: map[string]string{"title": "Original"}, Lyrics: "keep lyrics"}); err != nil {
				t.Fatal(err)
			}
			written, err := Write(path, Patch{
				Fields: map[string]string{"title": "Must stay original"}, Lyrics: "must keep lyrics",
				CoverFile: "../../resources/icon.png", RewriteCover: true, Overwrite: false,
			})
			if err != nil || written.Title != "Original" || written.Lyrics != "keep lyrics" {
				t.Fatal("cover rewrite affected protected fields", written, err)
			}
			got, err = exec.Command("ffmpeg", "-loglevel", "error", "-i", path, "-map", "0:v:0", "-c:v", "copy", "-f", "image2pipe", "-").Output()
			if err != nil || !bytes.Equal(got, replacement) {
				t.Fatal("explicit batch cover replacement was skipped", err)
			}
		})
	}
}

func TestRewriteCoverRequiresExistingImage(t *testing.T) {
	if err := Available(); err != nil {
		t.Skip(err)
	}
	path := testWAV(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Write(path, Patch{Fields: map[string]string{}, RewriteCover: true}); err == nil {
		t.Fatal("rewriting a missing cover reported success")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed cover rewrite changed the audio file", err)
	}
}
