package files

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var ErrNotImplemented = errors.New("file operation is not implemented on this platform")

type Stat struct {
	Size    int64     `json:"size"`
	ModTime time.Time `json:"modTime"`
	IsDir   bool      `json:"isDir"`
}

type Ref interface {
	ID() string
	Name() string
	DisplayPath() string
	Kind() string
	OpenRead() (io.ReadCloser, error)
	OpenWrite() (io.WriteCloser, error)
	Stat() (Stat, error)
	Delete() error
}

type PathRef struct {
	Path string `json:"path"`
}

func NewPathRef(path string) *PathRef {
	return &PathRef{Path: path}
}

func (r *PathRef) ID() string          { return "path:" + r.Path }
func (r *PathRef) Name() string        { return filepath.Base(r.Path) }
func (r *PathRef) DisplayPath() string { return r.Path }
func (r *PathRef) Kind() string        { return "path" }

func (r *PathRef) OpenRead() (io.ReadCloser, error) {
	return os.Open(r.Path)
}

func (r *PathRef) OpenWrite() (io.WriteCloser, error) {
	return os.OpenFile(r.Path, os.O_WRONLY|os.O_CREATE, 0o644)
}

func (r *PathRef) Stat() (Stat, error) {
	info, err := os.Stat(r.Path)
	if err != nil {
		return Stat{}, err
	}
	return Stat{Size: info.Size(), ModTime: info.ModTime(), IsDir: info.IsDir()}, nil
}

func (r *PathRef) Delete() error {
	return os.Remove(r.Path)
}

type SAFRef struct {
	URI        string `json:"uri"`
	DocumentID string `json:"documentId"`
	FileName   string `json:"fileName"`
}

func (r *SAFRef) ID() string          { return "saf:" + r.URI }
func (r *SAFRef) Name() string        { return r.FileName }
func (r *SAFRef) DisplayPath() string { return r.URI }
func (r *SAFRef) Kind() string        { return "saf" }

func (r *SAFRef) OpenRead() (io.ReadCloser, error)   { return nil, ErrNotImplemented }
func (r *SAFRef) OpenWrite() (io.WriteCloser, error) { return nil, ErrNotImplemented }
func (r *SAFRef) Stat() (Stat, error)                { return Stat{}, ErrNotImplemented }
func (r *SAFRef) Delete() error                      { return ErrNotImplemented }

var audioExtensions = map[string]string{
	".mp3":  "MP3",
	".flac": "FLAC",
	".m4a":  "M4A",
	".mp4":  "MP4",
	".ogg":  "OGG",
	".opus": "Opus",
	".wav":  "WAV",
	".aiff": "AIFF",
	".aif":  "AIFF",
	".ape":  "APE",
	".wv":   "WavPack",
	".dsf":  "DSF",
	".dff":  "DFF",
}

func IsAudio(name string) bool {
	_, ok := audioExtensions[strings.ToLower(filepath.Ext(name))]
	return ok
}

func AudioFormat(name string) string {
	return audioExtensions[strings.ToLower(filepath.Ext(name))]
}

func SanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "untitled"
	}
	replacer := strings.NewReplacer(
		"/", "_", "\\", "_", ":", "_", "*", "_", "?", "_",
		"\"", "_", "<", "_", ">", "_", "|", "_", "\x00", "",
	)
	name = replacer.Replace(name)
	name = strings.Trim(name, ". ")
	if name == "" {
		return "untitled"
	}
	const max = 180
	if len(name) > max {
		name = name[:max]
	}
	return name
}

func QuickHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return "", err
	}

	h := sha1.New()
	fmt.Fprintf(h, "%d:", info.Size())

	const window = 64 << 10
	buf := make([]byte, window)
	if n, err := f.Read(buf); err == nil || err == io.EOF {
		h.Write(buf[:n])
	}
	if info.Size() > window {
		if _, err := f.Seek(-window, io.SeekEnd); err == nil {
			if n, err := f.Read(buf); err == nil || err == io.EOF {
				h.Write(buf[:n])
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
