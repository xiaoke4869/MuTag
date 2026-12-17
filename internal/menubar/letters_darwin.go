//go:build darwin && !ios

package menubar

import (
	"math"
	"slices"

	"github.com/ebitengine/purego/objc"
)

type textRange struct{ location, length uintptr }

// Find the visible boundaries in the original layout. Use composed character
// ranges and the shaped glyph positions so accents, emoji and ligatures stay
// together. Keep a truncated tail (including the ellipsis) as one final piece.
func letterEdges(label objc.ID, width float64) []float64 {
	bounds := objc.Send[rect](label, objc.RegisterName("bounds"))
	box := objc.Send[rect](send(label, "cell"), objc.RegisterName("drawingRectForBounds:"), bounds)
	storage := send(send(class("NSTextStorage"), "alloc"), "initWithAttributedString:", send(label, "attributedStringValue"))
	defer send(storage, "release")
	layout := send(class("NSLayoutManager"), "new")
	defer send(layout, "release")
	container := send(send(class("NSTextContainer"), "alloc"), "initWithSize:", struct{ Width, Height float64 }{box.Width, bounds.Height * 2})
	defer send(container, "release")
	send(container, "setLineFragmentPadding:", 0.0)
	send(container, "setMaximumNumberOfLines:", 1)
	send(container, "setLineBreakMode:", 4)
	send(layout, "addTextContainer:", container)
	send(storage, "addLayoutManager:", layout)
	send(layout, "ensureLayoutForTextContainer:", container)
	count := uintptr(send(layout, "numberOfGlyphs"))
	if count == 0 {
		return nil
	}
	truncated := objc.Send[textRange](layout, objc.RegisterName("truncatedGlyphRangeInLineFragmentForGlyphAtIndex:"), 0)
	text := send(storage, "string")
	var starts []float64
	// Bound work even for malformed lyrics with thousands of zero-width marks.
	for i := uintptr(0); i < count && i < 256; {
		if truncated.length > 0 && i >= truncated.location {
			break
		}
		point := objc.Send[struct{ X, Y float64 }](layout, objc.RegisterName("locationForGlyphAtIndex:"), i)
		x := math.Round(box.X + point.X)
		if x >= width {
			break
		}
		starts = append(starts, max(0, x))
		index := send(layout, "characterIndexForGlyphAtIndex:", i)
		chars := objc.Send[textRange](text, objc.RegisterName("rangeOfComposedCharacterSequenceAtIndex:"), index)
		glyphs := objc.Send[textRange](layout, objc.RegisterName("glyphRangeForCharacterRange:actualCharacterRange:"), chars, uintptr(0))
		i = max(i+1, glyphs.location+glyphs.length)
	}
	if len(starts) == 0 {
		return nil
	}
	slices.Sort(starts)
	starts = slices.Compact(starts)
	used := objc.Send[rect](layout, objc.RegisterName("lineFragmentUsedRectForGlyphAtIndex:effectiveRange:"), 0, uintptr(0))
	end := min(width, math.Ceil(box.X+used.X+used.Width))
	if end <= starts[len(starts)-1] {
		return nil
	}
	return append(starts, end)
}

func (v *statusView) stopEntrance() {
	send(send(v.clip, "layer"), "removeAnimationForKey:", ns("transition"))
	if overlay := v.entrance; overlay != 0 {
		v.entrance = 0
		send(send(v.lyric, "layer"), "removeAnimationForKey:", ns("reveal"))
		send(overlay, "removeFromSuperlayer")
	}
}

// Snapshot only the visible start of the line. Each layer references a region
// of the same image. The text field remains responsible for layout and scrolling.
func (v *statusView) animateLetters(effect string, frame rect, width, limit float64) {
	edges := letterEdges(v.lyric, width)
	n := len(edges) - 1
	if n < 1 {
		return
	}
	visible := rect{Width: width, Height: frame.Height}
	rep := send(v.lyric, "bitmapImageRepForCachingDisplayInRect:", visible)
	if rep == 0 {
		return
	}
	send(v.lyric, "cacheDisplayInRect:toBitmapImageRep:", visible, rep)
	image := send(rep, "CGImage")
	if image == 0 {
		return
	}

	tx := class("CATransaction")
	send(tx, "begin")
	send(tx, "setDisableActions:", true)
	defer send(tx, "commit")
	overlay := send(class("CALayer"), "layer")
	send(overlay, "setFrame:", rect{Y: frame.Y, Width: width, Height: frame.Height})
	send(send(v.clip, "layer"), "addSublayer:", overlay)
	v.entrance = overlay
	// Keep the identity unique even when another line interrupts this one.
	send(overlay, "retain")
	done := objc.NewBlock(func(_ objc.Block) {
		if v.entrance == overlay {
			send(overlay, "removeFromSuperlayer")
			v.entrance = 0
		}
		send(overlay, "release")
	})
	send(tx, "setCompletionBlock:", uintptr(done))
	done.Release()

	full := .51 + min(.65, .065*float64(n-1))
	duration := min(full, limit)
	// Only the presentation layer is hidden. Cancelling restores the label
	// immediately, including on hover, pause and reduced-motion changes.
	keyframes(send(v.lyric, "layer"), "reveal", "opacity", duration, 0, nil, 0, 0)
	for i := 0; i < n; i++ {
		left, w := edges[i], edges[i+1]-edges[i]
		part := send(class("CALayer"), "layer")
		send(part, "setFrame:", rect{X: left, Width: w, Height: frame.Height})
		send(part, "setContents:", image)
		send(part, "setContentsRect:", rect{X: left / width, Width: w / width, Height: 1})
		send(overlay, "addSublayer:", part)
		if effect == "bounce" {
			span := .51 * duration / full
			delay := (duration - span) * float64(i) / float64(max(1, n-1))
			bounceLetter(part, span, delay)
		} else {
			focusLetter(part, duration, i, n)
		}
	}
}

// A backwards fill holds the first keyframe during the per-letter delay.
func keyframes(layer objc.ID, key, path string, duration, delay float64, times []float64, values ...float64) {
	anim := send(class("CAKeyframeAnimation"), "animationWithKeyPath:", ns(path))
	send(anim, "setDuration:", duration)
	send(anim, "setValues:", numbers(values...))
	if times != nil {
		send(anim, "setKeyTimes:", numbers(times...))
	}
	if delay > 0 {
		send(anim, "setBeginTime:", delay)
		send(anim, "setFillMode:", ns("backwards"))
		group := send(class("CAAnimationGroup"), "animation")
		send(group, "setDuration:", duration+delay)
		send(group, "setAnimations:", send(class("NSArray"), "arrayWithObject:", anim))
		anim = group
	}
	send(layer, "addAnimation:forKey:", anim, ns(key))
}

func bounceLetter(part objc.ID, span, delay float64) {
	keyframes(part, "opacity", "opacity", span, delay, []float64{0, .31, 1}, 0, 1, 1)
	keyframes(part, "fly", "transform.translation.x", span, delay, []float64{0, .11, .22, .33, .44, 1}, 22, 12, 5.5, 1.4, 0, 0)
	keyframes(part, "jump", "transform.translation.y", span, delay, []float64{0, .11, .22, .33, .44, .525, .61, .695, .78, .89, 1}, 11, 10.3, 8.25, 4.8, 0, 2.9, 3.9, 2.9, 0, 1, 0)
	keyframes(part, "tilt", "transform.rotation.z", span, delay, []float64{0, .44, 1}, -.42, 0, 0)
	keyframes(part, "impact", "transform.scale.y", span, delay, []float64{0, .32, .45, .56, .78, .88, 1}, .65, 1, .8, 1, .93, 1, 1)
}

func focusLetter(part objc.ID, duration float64, i, n int) {
	delay := float64((i*7)%11) * .027 * duration
	span := duration * .73
	offset := (float64(i) - float64(n-1)/2) * 3.12
	keyframes(part, "opacity", "opacity", span, delay, nil, 0, .16, .5, .84, 1)
	keyframes(part, "spread", "transform.translation.x", span, delay, nil, offset, .84*offset, .5*offset, .16*offset, 0)
	keyframes(part, "scale", "transform.scale", span, delay, nil, 1.32, 1.27, 1.16, 1.05, 1)
	blur := send(class("CIFilter"), "filterWithName:", ns("CIGaussianBlur"))
	if blur != 0 {
		send(blur, "setName:", ns("focus"))
		send(blur, "setValue:forKey:", send(class("NSNumber"), "numberWithDouble:", 0.0), ns("inputRadius"))
		send(part, "setFilters:", send(class("NSArray"), "arrayWithObject:", blur))
		keyframes(part, "blur", "filters.focus.inputRadius", span, delay, nil, 4.2, 3.5, 2.1, .67, 0)
	}
}
