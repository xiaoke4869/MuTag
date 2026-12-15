package tags

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"mutag/internal/metadata"
	"os"
	"path/filepath"
	"strings"
)

type sideChange struct {
	suffix  string
	old     []byte
	mode    os.FileMode
	existed bool
	written [32]byte
}

func (c sideChange) path(audio string) string {
	return strings.TrimSuffix(audio, filepath.Ext(audio)) + c.suffix
}
func prepareSide(audio, suffix string, data []byte, allowReplace bool) (sideChange, error) {
	c := sideChange{suffix: suffix, mode: 0600, written: sha256.Sum256(data)}
	if audio == "" || len(data) == 0 || len(data) > 12<<20 {
		return c, fmt.Errorf("无法保存 %s 文件", suffix)
	}
	if suffix == ".lrc" && (!metadata.Timed(string(data)) || len(data) > 8<<20) {
		return c, fmt.Errorf("同名 LRC 需要有效时间轴，文件不能超过 8 MB")
	}
	path := c.path(audio)
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if !info.Mode().IsRegular() || info.Size() > 12<<20 {
		return c, fmt.Errorf("拒绝覆盖特殊或过大的文件 %s", path)
	}
	if !allowReplace {
		return c, fmt.Errorf("同名 %s 文件已存在，请确认覆盖", suffix)
	}
	c.existed = true
	c.mode = info.Mode().Perm()
	c.old, err = os.ReadFile(path)
	return c, err
}

func atomicSide(path string, data []byte, mode os.FileMode, replace bool) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".mutag-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(mode); err == nil {
		_, err = f.Write(data)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if !replace {
		return moveExclusive(f.Name(), path)
	}
	return os.Rename(f.Name(), path)
}
func (c sideChange) check(audio string) error {
	path := c.path(audio)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 12<<20 {
		return fmt.Errorf("%s 文件已移动或更改，无法自动撤销", c.suffix)
	}
	data, err := os.ReadFile(path)
	if err != nil || sha256.Sum256(data) != c.written {
		return fmt.Errorf("%s 文件已被修改，已保留当前内容", c.suffix)
	}
	return nil
}
func (c sideChange) apply(audio string, data []byte) error {
	path := c.path(audio)
	if c.existed {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(c.old)) {
			return fmt.Errorf("写入前文件已变化")
		}
		current, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(current, c.old) {
			return fmt.Errorf("写入前文件已变化")
		}
	}
	return atomicSide(path, data, c.mode, c.existed)
}
func (s *tagSnapshot) restoreSides() error {
	for _, c := range s.sides {
		if err := c.check(s.track.Path); err != nil {
			return err
		}
	}
	for len(s.sides) > 0 {
		i := len(s.sides) - 1
		c := s.sides[i]
		path := c.path(s.track.Path)
		var err error
		if c.existed {
			err = atomicSide(path, c.old, c.mode, true)
		} else {
			err = os.Remove(path)
		}
		if err != nil {
			return err
		}
		s.sides = s.sides[:i]
	}
	return nil
}
