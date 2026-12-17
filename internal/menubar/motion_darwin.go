//go:build darwin && !ios

package menubar

import (
	"math"

	"github.com/ebitengine/purego/objc"
)

// Hold each end of the line. For a brief cue or an exceptionally long
// string, keep the normal truncation and full tooltip instead of racing.
func (d display) scrollDuration(distance float64) float64 {
	if !d.scroll || distance <= 0 || distance > 4096 {
		return 0
	}
	duration := max(0.8, distance/36)
	if d.end > d.start {
		duration = min(duration, d.end-d.start-0.8)
	}
	if duration < 0.6 || distance/duration > 100 {
		return 0
	}
	return duration
}

func (v *statusView) drawLyric(d display, position, height float64) {
	clip, text := send(v.clip, "layer"), send(v.lyric, "layer")
	v.stopEntrance()
	send(text, "removeAnimationForKey:", ns("scroll"))
	if d.text == "" {
		send(v.lyric, "setStringValue:", ns(""))
		return
	}
	// Animate only successive lines of the same uninterrupted stream.
	prev := v.last
	changedLine := d.playing && !(d.controls && v.hovered) && prev.playing && prev.line > 0 && prev.line+1 == d.line &&
		prev.revision == d.revision && prev.width == d.width && prev.text != d.text &&
		(d.end <= d.start || d.end-position >= 0.5)
	if changedLine {
		switch d.animation {
		case "fade":
			transition := send(class("CATransition"), "animation")
			send(transition, "setType:", ns("fade"))
			send(transition, "setDuration:", 0.16)
			send(clip, "addAnimation:forKey:", transition, ns("transition"))
		case "slide":
			transition := send(class("CATransition"), "animation")
			send(transition, "setType:", ns("moveIn"))
			send(transition, "setSubtype:", ns("fromBottom"))
			send(transition, "setDuration:", 0.24)
			send(clip, "addAnimation:forKey:", transition, ns("transition"))
		}
	}
	width := float64(d.width) - 8
	send(v.clip, "setFrame:", rect{X: 4, Width: width, Height: height})
	send(v.lyric, "setStringValue:", ns(d.text))
	natural := objc.Send[struct{ Width, Height float64 }](v.lyric, objc.RegisterName("intrinsicContentSize"))
	frame := rect{Y: math.Floor((height - natural.Height) / 2), Width: width, Height: natural.Height}
	distance := math.Ceil(natural.Width) - width
	duration := d.scrollDuration(distance)
	if duration > 0 {
		// The model frame rests at the end. Animate just the text back from
		// its starting offset without moving the button or its neighbors.
		frame.X = -distance
		frame.Width += distance
	}
	send(v.lyric, "setFrame:", frame)
	elapsed := max(0.0, position-d.start)
	const lead = 0.45
	if changedLine && (d.animation == "bounce" || d.animation == "focus") {
		limit := 1.16
		if d.end > d.start {
			limit = min(limit, (d.end-position)*0.5)
		}
		if duration > 0 {
			limit = min(limit, lead-elapsed)
		}
		if limit >= 0.24 {
			v.animateLetters(d.animation, frame, width, limit)
		}
	}
	if duration == 0 || elapsed >= lead+duration {
		return
	}
	// After a seek or resume, animate only the remaining distance. A time
	// offset on a full-length animation would wrap around at the end.
	anim := send(class("CAKeyframeAnimation"), "animationWithKeyPath:", ns("transform.translation.x"))
	remaining := lead + duration - elapsed
	if elapsed < lead {
		send(anim, "setValues:", numbers(distance, distance, 0))
		send(anim, "setKeyTimes:", numbers(0, (lead-elapsed)/remaining, 1))
	} else {
		send(anim, "setValues:", numbers(distance*remaining/duration, 0))
	}
	send(anim, "setDuration:", remaining)
	send(text, "addAnimation:forKey:", anim, ns("scroll"))
}

func numbers(values ...float64) objc.ID {
	array := send(class("NSMutableArray"), "array")
	for _, value := range values {
		send(array, "addObject:", send(class("NSNumber"), "numberWithDouble:", value))
	}
	return array
}
