package player

import (
	"context"
	"fmt"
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

	mu      sync.Mutex
	player  *audio.Player
	file    *os.File
	current domain.Track
	queue   []string
	index   int
	volume  float64
	status  string
	emit    func(domain.PlayerState)
}

func New(store storage.Store) *PlayerService {
	audio.SetLatency(audio.LatencyPlayback)
	return &PlayerService{
		store:  store,
		volume: 0.8,
		status: "stopped",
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
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stateLocked()
}

func (s *PlayerService) Play(ctx context.Context, trackID string) (domain.PlayerState, error) {
	s.mu.Lock()
	err := s.playIDLocked(ctx, trackID)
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
	s.player.Pause()
	s.status = "paused"
	s.syncMediaLocked()
	s.mu.Unlock()
	s.notify()
	return nil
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
	s.status = "stopped"
	s.queue = nil
	s.index = 0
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
		if len(s.queue) > 0 {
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
		s.player.Pause()
		s.status = "paused"
	} else {
		s.player.Play()
		s.status = "playing"
	}
	s.syncMediaLocked()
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
	return s.playIDLocked(ctx, s.queue[(s.index+1)%len(s.queue)])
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
	if s.player == nil {
		s.mu.Unlock()
		return fmt.Errorf("当前没有播放")
	}
	s.player.Seek(time.Duration(seconds * float64(time.Second)))
	s.syncMediaLocked()
	s.mu.Unlock()
	s.notify()
	return nil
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
	p, err := audio.OpenStream(f)
	if err != nil {
		f.Close()
		s.status = "error"
		return err
	}
	p.SetVolume(s.volume)
	if position > 0 {
		p.Seek(position)
	}
	p.OnEnd(func() { s.onEnd(p) })
	s.player = p
	s.file = f
	s.current = track
	s.status = "paused"
	mediaState := mygo.PlaybackPaused
	if playing {
		p.Play()
		s.status = "playing"
		mediaState = mygo.PlaybackPlaying
	}
	duration := p.Duration()
	if duration <= 0 {
		duration = time.Duration(track.Duration * float64(time.Second))
	}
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
	state := mygo.PlaybackPaused
	if s.status == "playing" {
		state = mygo.PlaybackPlaying
	}
	mygo.NowPlaying.SetPlayback(state, s.player.Position())
}

func (s *PlayerService) stopLocked() {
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
		TrackID: s.current.ID, Title: s.current.Title, Artist: s.current.Artist,
		Album: s.current.Album, CoverURL: s.current.CoverURL, Status: s.status,
		Volume: s.volume, QueueIndex: s.index, QueueLength: len(s.queue),
	}
	if s.player != nil {
		state.Position = s.player.Position().Seconds()
		state.Duration = s.player.Duration().Seconds()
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
