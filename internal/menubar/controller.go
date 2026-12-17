// Package menubar drives the status item independently of WebView visibility.
package menubar

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"mutag/internal/domain"
	"mutag/internal/lyrics"
)

type display struct {
	text, tip                  string
	width                      int
	controls, playing, enabled bool
	scroll                     bool
	animation                  string
	revision                   uint64
	line                       int // one-based, zero for the title
	start, end                 float64
}

func render(cfg domain.MenuBarSettings, s domain.PlayerState, cues []lyrics.Cue) (display, time.Duration) {
	if !cfg.Enabled {
		return display{}, 0
	}
	d := display{controls: cfg.Mode != "lyrics", playing: s.Status == "playing", enabled: s.QueueLength > 0}
	if s.TrackID == "" || s.Status == "stopped" || s.Status == "error" {
		d.tip = "打开 MuTag"
		if !d.enabled {
			d.controls = false
		}
		return d, 0
	}
	title := s.Title
	if title == "" {
		title = "未命名"
	}
	d.tip = title
	if s.Artist != "" {
		d.tip += " · " + s.Artist
	}
	if cfg.Mode == "controls" {
		return d, 0
	}
	if !d.playing && cfg.HidePaused {
		// Keep the play button under the pointer when pausing and resuming.
		if d.controls {
			d.width = cfg.Width
		}
		return d, 0
	}
	d.width = cfg.Width
	d.text = d.tip
	if cfg.TitleOnly {
		d.text = title
	}
	index := lyrics.Current(cues, s.Position)
	if index >= 0 {
		d.line, d.revision = index+1, s.Revision
		d.start, d.end = cues[index].Time, s.Duration
		if index+1 < len(cues) {
			d.end = cues[index+1].Time
		}
		d.scroll = cfg.ScrollLong && d.playing
		d.animation = cfg.Animation
		if d.animation == "" {
			if cfg.Fade {
				d.animation = "fade"
			} else {
				d.animation = "none"
			}
		}
		if d.animation == "fade" && !cfg.Fade {
			d.animation = "none"
		}
		if !d.playing {
			d.animation = "none"
		}
		line := cues[index].Text
		d.tip += "\n" + line
		first, rest, _ := strings.Cut(line, "\n")
		d.text = first
		if cfg.Translation && rest != "" {
			d.text, _, _ = strings.Cut(rest, "\n")
		}
	}
	if !d.playing || index+1 >= len(cues) {
		return d, 0
	}
	// Recheck the decoder clock at line boundaries and during long gaps.
	delay := min(2.0, cues[index+1].Time-s.Position)
	return d, max(15*time.Millisecond, time.Duration(delay*float64(time.Second)))
}

type controller struct {
	state  func() domain.PlayerState
	config func() domain.MenuBarSettings
	load   func(context.Context, string) []lyrics.Cue
	draw   func(display, float64)
	wake   chan struct{}
	track  atomic.Pointer[string]
	reload atomic.Bool
}

// State changes can coalesce. Always read a fresh snapshot on the worker,
// including after a seek, instead of queueing potentially stale positions.
func (c *controller) update() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *controller) edited(id string) {
	if track := c.track.Load(); track != nil && *track == id {
		c.reload.Store(true)
		c.update()
	}
}

// Each request owns its reply channel. A late reply from A cannot replace B,
// even after switching A → B → A. Release the context when the read finishes.
func (c *controller) loadTrack(ctx context.Context, id string) (<-chan []lyrics.Cue, context.CancelFunc) {
	request, cancel := context.WithCancel(ctx)
	reply := make(chan []lyrics.Cue, 1)
	go func() {
		defer cancel()
		reply <- c.load(request, id)
	}()
	return reply, cancel
}

func (c *controller) run(ctx context.Context) {
	var current string
	var cues []lyrics.Cue
	var pending <-chan []lyrics.Cue
	var previous display
	var tick <-chan time.Time
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	cancel := func() {}
	defer func() { cancel() }()
	for {
		cfg := c.config()
		var state domain.PlayerState
		if cfg.Enabled {
			state = c.state()
		}
		id := state.TrackID
		if cfg.Mode == "controls" || state.Status == "stopped" || state.Status == "error" {
			id = ""
		}
		reload := c.reload.Swap(false)
		if id != current || reload {
			cancel()
			current, cues, pending = id, nil, nil
			c.track.Store(&id)
			if id != "" {
				pending, cancel = c.loadTrack(ctx, id)
			}
		}
		next, delay := render(cfg, state, cues)
		if next != previous {
			// Keep the moving clock out of display equality. Background
			// checks and volume changes must not restart an animation.
			c.draw(next, state.Position)
			previous = next
		}
		timer.Stop()
		tick = nil
		if delay > 0 {
			timer.Reset(delay)
			tick = timer.C
		}
		select {
		case <-ctx.Done():
			return
		case <-c.wake:
		case <-tick:
		case cues = <-pending:
			pending = nil
		}
	}
}
