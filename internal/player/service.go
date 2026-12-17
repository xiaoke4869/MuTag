package player

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/flac"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/mp4"
	_ "github.com/egoist/mygo/audio/vorbis"

	"mutag/internal/domain"
	"mutag/internal/storage"
	"mutag/internal/tags"
)

type PlayerService struct {
	store storage.Store

	mu               sync.Mutex
	player           *audio.Player
	file             *os.File
	current          domain.Track
	queue            []string
	index            int
	shuffleRemaining []int
	volume           float64
	status           string
	mode             string
	emit             func(domain.PlayerState)
	pauseCheck       *time.Timer
	highlight        *domain.Highlight
	playHighlights   bool
	fullDuration     time.Duration
	revision         uint64
}

func New(store storage.Store) *PlayerService {
	audio.SetLatency(audio.LatencyPlayback)
	return &PlayerService{
		store:  store,
		volume: 0.8,
		status: "stopped",
		mode:   "order",
	}
}

func SetEmitter(s *PlayerService, fn func(domain.PlayerState)) {
	s.setEmitter(fn)
}

func (s *PlayerService) setEmitter(fn func(domain.PlayerState)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emit = fn
}

func (s *PlayerService) State() domain.PlayerState {
	s.advanceEnded()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stateLocked()
}

// Some audio backends deliver OnEnd only after their output callback has
// drained. State is polled by the UI, so use the observed end position as a
// second, idempotent advance path. The player identity check prevents a stale
// callback or poll from advancing a newer stream.
func (s *PlayerService) advanceEnded() {
	s.mu.Lock()
	if s.player == nil || s.status != "playing" || s.player.Playing() {
		s.mu.Unlock()
		return
	}
	position := s.player.Position()
	duration := s.player.Duration()
	if duration <= 0 {
		duration = time.Duration(s.current.Duration * float64(time.Second))
	}
	if duration <= 0 || position+50*time.Millisecond < duration {
		s.mu.Unlock()
		return
	}
	p := s.player
	if p.Err() != nil {
		s.stopLocked()
		s.status = "error"
		mygo.NowPlaying.Clear()
	} else if s.mode == "single" {
		_ = s.playIDLocked(context.Background(), s.current.ID)
	} else {
		_ = s.nextLocked(context.Background())
	}
	s.mu.Unlock()
	s.notify()
}

func (s *PlayerService) Play(ctx context.Context, trackID string) (domain.PlayerState, error) {
	s.mu.Lock()
	err := s.playIDLocked(ctx, trackID)
	if err == nil {
		s.resetShuffleLocked()
	}
	s.mu.Unlock()
	s.notify()
	return s.State(), err
}

func (s *PlayerService) playIDLocked(ctx context.Context, trackID string) error {
	track, err := s.store.GetTrack(ctx, trackID)
	if err != nil {
		return err
	}

	if len(s.queue) == 0 || !contains(s.queue, trackID) {
		s.queue = []string{trackID}
		s.index = 0
	} else {
		for i, id := range s.queue {
			if id == trackID {
				s.index = i
				break
			}
		}
	}
	return s.openLocked(track, 0, true)
}

func (s *PlayerService) resetShuffleLocked() {
	s.shuffleRemaining = nil
	if s.mode != "shuffle" {
		return
	}
	for i := range s.queue {
		if i != s.index {
			s.shuffleRemaining = append(s.shuffleRemaining, i)
		}
	}
	rand.Shuffle(len(s.shuffleRemaining), func(i, j int) {
		s.shuffleRemaining[i], s.shuffleRemaining[j] = s.shuffleRemaining[j], s.shuffleRemaining[i]
	})
}

func (s *PlayerService) SetQueue(ctx context.Context, ids []string, start int) error {
	s.mu.Lock()
	s.queue = append([]string(nil), ids...)
	if len(s.queue) == 0 {
		s.index = 0
	} else {
		if start < 0 {
			start = 0
		}
		if start >= len(s.queue) {
			start = len(s.queue) - 1
		}
		s.index = start
	}
	s.resetShuffleLocked()
	s.mu.Unlock()
	s.notify()
	return nil
}

func (s *PlayerService) SetMode(ctx context.Context, mode string) error {
	if mode != "order" && mode != "repeat" && mode != "shuffle" && mode != "single" {
		return fmt.Errorf("无效的播放模式")
	}
	s.mu.Lock()
	s.mode = mode
	s.resetShuffleLocked()
	s.mu.Unlock()
	s.notify()
	return nil
}

func (s *PlayerService) Pause(ctx context.Context) error {
	s.mu.Lock()
	if s.player == nil {
		s.mu.Unlock()
		return fmt.Errorf("当前没有播放")
	}
	s.pauseLocked()
	s.mu.Unlock()
	s.notify()
	return nil
}

// LatencyPlayback can drain roughly 250 ms of audio after Pause. Publish the
// final audible position once, even when the WebView is hidden. The timer
// identity also guards against an already-running callback from an old pause.
func (s *PlayerService) pauseLocked() {
	s.player.Pause()
	s.status = "paused"
	s.syncMediaLocked()
	var check *time.Timer
	check = time.AfterFunc(350*time.Millisecond, func() {
		s.mu.Lock()
		if s.pauseCheck != check {
			s.mu.Unlock()
			return
		}
		s.syncMediaLocked()
		s.mu.Unlock()
		s.notify()
	})
	s.pauseCheck = check
}

func (s *PlayerService) cancelPauseCheckLocked() {
	if s.pauseCheck != nil {
		s.pauseCheck.Stop()
		s.pauseCheck = nil
	}
}

func (s *PlayerService) Resume(ctx context.Context) error {
	s.mu.Lock()
	if s.player == nil {
		s.mu.Unlock()
		return fmt.Errorf("当前没有播放")
	}
	s.player.Play()
	s.status = "playing"
	s.syncMediaLocked()
	s.mu.Unlock()
	s.notify()
	return nil
}

func Reset(s *PlayerService) {
	s.mu.Lock()
	s.stopLocked()
	mygo.NowPlaying.Clear()
	s.current = domain.Track{}
	s.highlight = nil
	s.status = "stopped"
	s.queue = nil
	s.index = 0
	s.mu.Unlock()
	s.notify()
}

func RemoveTracks(s *PlayerService, ids []string) {
	remove := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		remove[id] = struct{}{}
	}
	s.mu.Lock()
	currentRemoved := false
	removedBefore := 0
	kept := make([]string, 0, len(s.queue))
	for i, id := range s.queue {
		if _, ok := remove[id]; ok {
			if i < s.index {
				removedBefore++
			}
			if id == s.current.ID {
				currentRemoved = true
			}
			continue
		}
		kept = append(kept, id)
	}
	s.queue = kept
	if currentRemoved {
		s.stopLocked()
		mygo.NowPlaying.Clear()
		s.current = domain.Track{}
		s.highlight = nil
		s.status = "stopped"
		s.index = 0
	} else if len(kept) == 0 {
		s.index = 0
	} else {
		s.index = min(max(s.index-removedBefore, 0), len(kept)-1)
	}
	s.mu.Unlock()
	s.notify()
}

func (s *PlayerService) Stop(ctx context.Context) error {
	s.mu.Lock()
	s.stopLocked()
	mygo.NowPlaying.Clear()
	s.status = "stopped"
	s.mu.Unlock()
	s.notify()
	return nil
}

func (s *PlayerService) Toggle(ctx context.Context) error {
	s.mu.Lock()
	if s.player == nil {
		id := ""
		if s.mode == "shuffle" && len(s.queue) > 0 {
			s.shuffleRemaining = make([]int, len(s.queue))
			for i := range s.queue {
				s.shuffleRemaining[i] = i
			}
			rand.Shuffle(len(s.shuffleRemaining), func(i, j int) {
				s.shuffleRemaining[i], s.shuffleRemaining[j] = s.shuffleRemaining[j], s.shuffleRemaining[i]
			})
			next := s.shuffleRemaining[0]
			s.shuffleRemaining = s.shuffleRemaining[1:]
			id = s.queue[next]
			err := s.playIDLocked(ctx, id)
			s.mu.Unlock()
			s.notify()
			return err
		} else if len(s.queue) > 0 {
			id = s.queue[s.index]
		}
		s.mu.Unlock()
		if id != "" {
			_, err := s.Play(ctx, id)
			return err
		}
		return fmt.Errorf("队列为空")
	}
	if s.status == "playing" {
		s.pauseLocked()
	} else {
		s.player.Play()
		s.status = "playing"
		s.syncMediaLocked()
	}
	s.mu.Unlock()
	s.notify()
	return nil
}

func (s *PlayerService) Next(ctx context.Context) (domain.PlayerState, error) {
	s.mu.Lock()
	err := s.nextLocked(ctx)
	s.mu.Unlock()
	s.notify()
	return s.State(), err
}

func (s *PlayerService) nextLocked(ctx context.Context) error {
	if len(s.queue) == 0 {
		return fmt.Errorf("队列为空")
	}
	if s.mode == "shuffle" {
		if len(s.queue) == 1 {
			s.stopLocked()
			s.status = "stopped"
			mygo.NowPlaying.Clear()
			return nil
		}
		if len(s.shuffleRemaining) == 0 {
			s.stopLocked()
			s.status = "stopped"
			mygo.NowPlaying.Clear()
			return nil
		}
		next := s.shuffleRemaining[0]
		s.shuffleRemaining = s.shuffleRemaining[1:]
		return s.playIDLocked(ctx, s.queue[next])
	}
	if s.index+1 >= len(s.queue) {
		if s.mode != "repeat" {
			s.stopLocked()
			s.status = "stopped"
			mygo.NowPlaying.Clear()
			return nil
		}
		return s.playIDLocked(ctx, s.queue[0])
	}
	return s.playIDLocked(ctx, s.queue[s.index+1])
}

func (s *PlayerService) Prev(ctx context.Context) (domain.PlayerState, error) {
	s.mu.Lock()
	if len(s.queue) == 0 {
		s.mu.Unlock()
		return s.State(), fmt.Errorf("队列为空")
	}
	err := s.playIDLocked(ctx, s.queue[(s.index+len(s.queue)-1)%len(s.queue)])
	s.mu.Unlock()
	s.notify()
	return s.State(), err
}

func (s *PlayerService) Seek(ctx context.Context, seconds float64) error {
	s.mu.Lock()
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		s.mu.Unlock()
		return fmt.Errorf("无效的播放位置")
	}
	if s.player == nil {
		if s.current.ID == "" {
			s.mu.Unlock()
			return fmt.Errorf("当前没有播放")
		}
		if s.playHighlights && s.highlight != nil {
			seconds = max(s.highlight.Start, min(seconds, s.highlight.End-0.001))
		}
		err := s.openLocked(s.current, time.Duration(max(0, seconds)*float64(time.Second)), true)
		s.mu.Unlock()
		s.notify()
		return err
	}
	if s.playHighlights && s.highlight != nil {
		seconds = max(s.highlight.Start, min(seconds, s.highlight.End-0.001))
	}
	s.player.Seek(time.Duration(max(0, seconds) * float64(time.Second)))
	s.revision++
	s.syncMediaLocked()
	s.mu.Unlock()
	s.notify()
	return nil
}

// SaveHighlight checks the active track while holding the same lock as a switch.
func (s *PlayerService) SaveHighlight(ctx context.Context, trackID string, start, end float64) error {
	unlock := s.store.LockTrackChanges()
	defer unlock()
	s.mu.Lock()
	if s.player == nil || s.current.ID != trackID {
		s.mu.Unlock()
		return fmt.Errorf("歌曲已切换，请重新选择高光片段")
	}
	if math.IsNaN(start) || math.IsNaN(end) || math.IsInf(start, 0) || math.IsInf(end, 0) || start < 0 || end <= start || end > s.fullDuration.Seconds() {
		s.mu.Unlock()
		return fmt.Errorf("无效的高光片段")
	}
	h := domain.Highlight{TrackID: trackID, Start: start, End: end}
	err := s.store.SaveHighlight(ctx, h)
	if err == nil {
		s.highlight = &h
		if s.playHighlights {
			err = s.reopenRangeLocked()
		}
	}
	s.mu.Unlock()
	s.notify()
	return err
}
func (s *PlayerService) RemoveHighlight(ctx context.Context, trackID string) error {
	unlock := s.store.LockTrackChanges()
	defer unlock()
	s.mu.Lock()
	err := s.store.RemoveHighlight(ctx, trackID)
	if err == nil && s.current.ID == trackID {
		hadHighlight := s.highlight != nil
		s.highlight = nil
		if s.playHighlights && hadHighlight {
			err = s.reopenRangeLocked()
		}
	}
	s.mu.Unlock()
	s.notify()
	return err
}

// SetPlayHighlights applies a saved preference to the active stream immediately.
func SetPlayHighlights(s *PlayerService, enabled bool) {
	s.mu.Lock()
	if s.playHighlights != enabled {
		s.playHighlights = enabled
		if s.highlight != nil {
			_ = s.reopenRangeLocked()
		}
	}
	s.mu.Unlock()
	s.notify()
}
func (s *PlayerService) reopenRangeLocked() error {
	if s.player == nil {
		return nil
	}
	position, playing := s.player.Position(), s.status == "playing"
	return s.openLocked(s.current, position, playing)
}

func (s *PlayerService) SetVolume(ctx context.Context, volume float64) error {
	if volume < 0 {
		volume = 0
	}
	if volume > 1 {
		volume = 1
	}
	s.mu.Lock()
	s.volume = volume
	if s.player != nil {
		s.player.SetVolume(volume)
	}
	s.mu.Unlock()
	s.notify()
	return nil
}

// WriteGuard keeps a decoder from reading through a rewritten tag block. Hold
// the lock across the local change so a track switch cannot open a partial file.
func WriteGuard(s *PlayerService) func(domain.Track) func() {
	return func(track domain.Track) func() {
		s.mu.Lock()
		if s.player == nil || s.current.ID != track.ID {
			return s.mu.Unlock
		}
		position, playing := s.player.Position(), s.player.Playing()
		s.stopLocked()
		return func() {
			if latest, err := s.store.GetTrack(context.Background(), track.ID); err == nil {
				track = latest
			}
			if err := s.openLocked(track, position, playing); err != nil {
				s.status = "error"
				mygo.NowPlaying.Clear()
			}
			s.mu.Unlock()
			s.notify()
		}
	}
}

func (s *PlayerService) onEnd(p *audio.Player) {
	s.mu.Lock()
	// OnEnd runs asynchronously, also on decoder errors. Only the active
	// stream reaching its natural end may advance the queue.
	if s.player != p || s.status != "playing" || p.Playing() {
		s.mu.Unlock()
		return
	}
	if p.Err() != nil {
		s.stopLocked()
		s.status = "error"
		mygo.NowPlaying.Clear()
	} else if s.mode == "single" {
		_ = s.playIDLocked(context.Background(), s.current.ID)
	} else {
		_ = s.nextLocked(context.Background())
	}
	s.mu.Unlock()
	s.notify()
}

func (s *PlayerService) openLocked(track domain.Track, position time.Duration, playing bool) error {
	s.stopLocked()
	defer func() {
		if s.player == nil {
			s.status = "error"
			mygo.NowPlaying.Clear()
		}
	}()
	if track.Path == "" {
		return fmt.Errorf("该曲目没有本地文件")
	}
	f, err := os.Open(track.Path)
	if err != nil {
		s.status = "error"
		return err
	}
	decoder, _, err := audio.NewDecoder(f)
	if err != nil {
		f.Close()
		s.status = "error"
		return err
	}
	s.fullDuration = time.Duration(track.Duration * float64(time.Second))
	if decoder.Len() > 0 {
		s.fullDuration = time.Duration(float64(decoder.Len()) / float64(decoder.SampleRate()) * float64(time.Second))
	}
	s.highlight, err = s.store.GetHighlight(context.Background(), track.ID)
	if err != nil {
		f.Close()
		return err
	}
	if h := s.highlight; h != nil && s.fullDuration > 0 {
		if h.Start >= s.fullDuration.Seconds() {
			s.highlight = nil
		} else {
			h.End = min(h.End, s.fullDuration.Seconds())
		}
	}
	if h := s.highlight; s.playHighlights && h != nil && h.Start >= 0 && h.End > h.Start && h.Start < s.fullDuration.Seconds() {
		end := min(h.End, s.fullDuration.Seconds())
		if position.Seconds() < h.Start || position.Seconds() >= end {
			position = time.Duration(h.Start * float64(time.Second))
		}
		decoder = &rangeDecoder{Decoder: decoder, end: int64(math.Round(end * float64(decoder.SampleRate())))}
	}
	p := audio.NewPlayer(decoder)
	p.SetVolume(s.volume)
	if position > 0 {
		p.Seek(position)
	}
	p.OnEnd(func() { s.onEnd(p) })
	s.player = p
	s.revision++
	s.file = f
	s.current = track
	s.status = "paused"
	mediaState := mygo.PlaybackPaused
	if playing {
		p.Play()
		s.status = "playing"
		mediaState = mygo.PlaybackPlaying
	}
	duration := s.fullDuration
	commands := mygo.MediaNext | mygo.MediaPrevious | mygo.MediaPlay | mygo.MediaPause | mygo.MediaStop
	if duration > 0 {
		commands |= mygo.MediaSeek
	}
	mygo.NowPlaying.Set(mygo.NowPlayingInfo{
		Title:    track.Title,
		Artist:   track.Artist,
		Album:    track.Album,
		Artwork:  tags.Artwork(track.Path),
		Duration: duration, Position: p.Position(), State: mediaState,
		Commands: commands,
	})
	return nil
}

func (s *PlayerService) syncMediaLocked() {
	s.cancelPauseCheckLocked()
	state := mygo.PlaybackPaused
	if s.status == "playing" {
		state = mygo.PlaybackPlaying
	}
	mygo.NowPlaying.SetPlayback(state, s.player.Position())
}

func (s *PlayerService) stopLocked() {
	s.cancelPauseCheckLocked()
	if s.player != nil {
		s.player.Close()
		s.player = nil
	}
	if s.file != nil {
		s.file.Close()
		s.file = nil
	}
}

func (s *PlayerService) stateLocked() domain.PlayerState {
	state := domain.PlayerState{
		Revision: s.revision,
		TrackID:  s.current.ID, Title: s.current.Title, Artist: s.current.Artist,
		Album: s.current.Album, CoverURL: s.current.CoverURL, Status: s.status,
		Highlight: s.highlight, Volume: s.volume, QueueIndex: s.index, QueueLength: len(s.queue), Mode: s.mode,
	}
	if s.player != nil {
		state.Position = s.player.Position().Seconds()
		state.Duration = s.fullDuration.Seconds()
		if state.Duration <= 0 {
			state.Duration = s.current.Duration
		}
	}
	return state
}

func (s *PlayerService) notify() {
	state := s.State()
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	if emit != nil {
		emit(state)
	}
}

func contains(ids []string, id string) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}
