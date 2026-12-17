package player

import (
	"io"

	"github.com/egoist/mygo/audio"
)

// A bounded decoder keeps absolute timeline positions and ends at the selected
// frame. The audio pipeline itself enforces the boundary, even without a UI.
type rangeDecoder struct {
	audio.Decoder
	end, position int64
}

func (d *rangeDecoder) Len() int64 { return d.end }
func (d *rangeDecoder) SetPosition(frame int64) error {
	frame = max(0, min(frame, d.end))
	if err := d.Decoder.SetPosition(frame); err != nil {
		return err
	}
	d.position = frame
	return nil
}
func (d *rangeDecoder) Read(buf []float32) (int, error) {
	remaining := (d.end - d.position) * int64(d.Channels())
	if remaining <= 0 {
		return 0, io.EOF
	}
	if int64(len(buf)) > remaining {
		buf = buf[:remaining]
	}
	n, err := d.Decoder.Read(buf)
	d.position += int64(n / d.Channels())
	if err == nil && d.position >= d.end {
		err = io.EOF
	}
	return n, err
}
