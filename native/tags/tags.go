// Package tagsnative binds the Rust mygo_tags library through MyGo's ffi
// package. The Rust side owns all tag IO; this package only converts JSON and
// releases strings the library returns.
package tagsnative

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"unsafe"

	"github.com/egoist/mygo/ffi"
)

//go:generate go tool mygo native build -target host .

//go:embed mygo-plugin.json
var manifest []byte

var lib = ffi.New("mygo_tags", manifest)

var fns struct {
	ABIVersion func() uint32                                  `ffi:"mygo_tags_abi_version"`
	Cover      func(path string) unsafe.Pointer               `ffi:"mygo_tags_cover"`
	Read       func(path string) unsafe.Pointer               `ffi:"mygo_tags_read"`
	Write      func(path, patchJSON string) unsafe.Pointer    `ffi:"mygo_tags_write"`
	Snapshot   func(path string) unsafe.Pointer               `ffi:"mygo_tags_snapshot"`
	Restore    func(path, snapshotJSON string) unsafe.Pointer `ffi:"mygo_tags_restore"`
	Free       func(value unsafe.Pointer)                     `ffi:"mygo_tags_free"`
}

const abiVersion = 1

// Available reports whether the native library can be loaded and speaks the
// ABI this package expects.
func Available() error {
	if err := lib.Bind(&fns); err != nil {
		return fmt.Errorf("加载原生标签模块失败: %w", err)
	}
	if version := fns.ABIVersion(); version != abiVersion {
		return fmt.Errorf("原生标签模块 ABI 不匹配: 得到 %d，期望 %d", version, abiVersion)
	}
	return nil
}

// TagSet mirrors the JSON returned by the Rust tag reader.
type TagSet struct {
	Duration    float64 `json:"duration"`
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	AlbumArtist string  `json:"albumArtist"`
	Album       string  `json:"album"`
	TrackNo     int     `json:"trackNo"`
	DiscNo      int     `json:"discNo"`
	Year        int     `json:"year"`
	Genre       string  `json:"genre"`
	Comment     string  `json:"comment"`
	Lyrics      string  `json:"lyrics"`
	HasCover    bool    `json:"hasCover"`
	Path        string  `json:"path"`
	Format      string  `json:"format"`
}

// Patch is the write request sent to the Rust library. CoverFile is a local
// temporary file the Go adapter prepared after downloading CoverURL.
type Patch struct {
	Fields       map[string]string `json:"fields"`
	CoverFile    string            `json:"coverFile"`
	RewriteCover bool              `json:"rewriteCover"`
	Lyrics       string            `json:"lyrics"`
	Overwrite    bool              `json:"overwrite"`
	WriteSidecar bool              `json:"writeSidecar"`
	ID3Version   string            `json:"id3Version"`
}

type response struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *responseError  `json:"error"`
}

type responseError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func call(fn func() unsafe.Pointer, out any) error {
	if err := lib.Bind(&fns); err != nil {
		return fmt.Errorf("加载原生标签模块失败: %w", err)
	}

	ptr := fn()
	if ptr == nil {
		return errors.New("原生标签模块返回了空指针")
	}
	defer fns.Free(ptr)

	var envelope response
	if err := json.Unmarshal([]byte(ffi.GoString(ptr)), &envelope); err != nil {
		return fmt.Errorf("解析原生标签响应失败: %w", err)
	}
	if !envelope.OK {
		if envelope.Error != nil {
			return fmt.Errorf("%s: %s", envelope.Error.Code, envelope.Error.Message)
		}
		return errors.New("原生标签模块返回未知错误")
	}
	if out != nil && len(envelope.Data) > 0 {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			return fmt.Errorf("解析原生标签数据失败: %w", err)
		}
	}
	return nil
}

func Read(path string) (TagSet, error) {
	var set TagSet
	err := call(func() unsafe.Pointer { return fns.Read(path) }, &set)
	return set, err
}

func Cover(path string) (string, error) {
	var url string
	err := call(func() unsafe.Pointer { return fns.Cover(path) }, &url)
	return url, err
}

func Write(path string, patch Patch) (TagSet, error) {
	raw, err := json.Marshal(patch)
	if err != nil {
		return TagSet{}, fmt.Errorf("编码标签补丁失败: %w", err)
	}

	var set TagSet
	err = call(func() unsafe.Pointer { return fns.Write(path, string(raw)) }, &set)
	return set, err
}

func Snapshot(path string) (string, error) {
	var snapshot string
	err := call(func() unsafe.Pointer { return fns.Snapshot(path) }, &snapshot)
	return snapshot, err
}

func Restore(path, snapshot string) (TagSet, error) {
	var set TagSet
	err := call(func() unsafe.Pointer { return fns.Restore(path, snapshot) }, &set)
	return set, err
}
