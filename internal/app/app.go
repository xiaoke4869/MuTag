package app

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"mutag/internal/domain"
	"mutag/internal/download"
	"mutag/internal/jobs"
	"mutag/internal/library"
	"mutag/internal/metadata"
	"mutag/internal/player"
	"mutag/internal/scan"
	"mutag/internal/settings"
	"mutag/internal/storage"
	"mutag/internal/system"
	"mutag/internal/tags"
)

const version = "0.1.0"

var (
	playerEvent   = mygo.NewEvent[domain.PlayerState]("player")
	scanEvent     = mygo.NewEvent[domain.ScanEvent]("scan")
	downloadEvent = mygo.NewEvent[domain.DownloadEvent]("download")
	libraryEvent  = mygo.NewEvent[domain.LibraryEvent]("library")
)

type App struct {
	downloadScanMu sync.Mutex
	desktop        DesktopService
	store          storage.Store
	System         *system.SystemService
	Library        *library.LibraryService
	Scan           *scan.ScanService
	Tags           *tags.TagsService
	Downloads      *download.DownloadService
	Player         *player.PlayerService
	Settings       *settings.SettingsService
	Jobs           *jobs.JobsService
}

func New() (*App, error) {
	userData, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return nil, fmt.Errorf("user data path: %w", err)
	}
	cache, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		cache = filepath.Join(userData, "cache")
	}
	if err := os.MkdirAll(userData, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return nil, err
	}

	generating := os.Getenv("MYGO_GENERATE") != ""
	var store storage.Store
	if generating {
		store = storage.NewMemory()
	} else {
		store = openLibrary(userData)
	}

	set := settings.New(userData)
	meta := metadata.New(set)
	tagService := tags.New(store, meta)
	if !generating {
		if err := tagService.EnableNative(); err != nil {
			log.Printf("native tag engine unavailable, using index only: %v", err)
		}
	}
	scanService := scan.New(store)
	scan.SetReader(scanService, tags.Reader(tagService))
	downloadService := download.New(store, func() string { return set.Get().DownloadDir })
	playerService := player.New(store)
	player.SetPlayHighlights(playerService, set.Get().PlayHighlights)
	settings.OnPlaybackChange(set, func(enabled bool) { player.SetPlayHighlights(playerService, enabled) })
	tags.SetWriteGuard(tagService, player.WriteGuard(playerService))
	systemService := system.New(store, version, userData, cache)
	jobService := jobs.New(store)

	return &App{
		store:     store,
		System:    systemService,
		Library:   library.New(store, scanService, tagService, playerService),
		Scan:      scanService,
		Tags:      tagService,
		Downloads: downloadService,
		Player:    playerService,
		Settings:  set,
		Jobs:      jobService,
	}, nil
}

func (a *App) Bind() {
	mygo.BindWindowControls()
	mygo.Bind(a.System)
	mygo.Bind(a.Library)
	mygo.Bind(a.Scan)
	mygo.Bind(a.Tags)
	mygo.Bind(a.Downloads)
	mygo.Bind(a.Player)
	mygo.Bind(a.Settings)
	mygo.Bind(&a.desktop)
	mygo.Bind(a.Jobs)
}

func (a *App) OpenWindow() {
	mygo.App.WhenReady(func() {
		opts := mygo.WindowOptions{
			Title:           "MuTag",
			Width:           1280,
			Height:          820,
			MinWidth:        960,
			MinHeight:       640,
			BackgroundColor: "#242426",
			StateKey:        "main",
			URL:             "/",
		}
		if runtime.GOOS == "darwin" {
			opts.TitleBarStyle = mygo.TitleBarHidden
			opts.TrafficLightPosition = &mygo.Point{X: 20, Y: 21}
		}
		win := mygo.NewWindow(opts)
		a.desktop.install(win, a.Settings)

		updateMenu := a.installPlayback(win)
		player.SetEmitter(a.Player, func(state domain.PlayerState) {
			updateMenu()
			_ = playerEvent.Broadcast(state)
		})
		scan.SetEmitter(a.Scan, func(event domain.ScanEvent) {
			_ = scanEvent.Emit(win, event)
		})
		download.SetEmitter(a.Downloads, func(event domain.DownloadEvent) {
			_ = downloadEvent.Emit(win, event)
			if event.Status == "done" {
				go a.scanDownloadedFile(event.ID)
			}
		})
		_ = libraryEvent.Emit(win, domain.LibraryEvent{Reason: "ready", Count: 0})
	})
}

func (a *App) scanDownloadedFile(id string) {
	a.downloadScanMu.Lock()
	defer a.downloadScanMu.Unlock()
	ctx := context.Background()
	jobs, err := a.Downloads.List(ctx)
	if err != nil {
		log.Printf("download scan: list downloads: %v", err)
		return
	}
	var directory string
	for _, job := range jobs {
		if job.ID == id && job.Status == "done" {
			directory = job.Directory
			if job.Output != "" {
				directory = filepath.Dir(job.Output)
			}
			break
		}
	}
	if directory == "" {
		return
	}
	roots, err := a.Scan.ListRoots(ctx)
	if err != nil {
		log.Printf("download scan: list roots: %v", err)
		return
	}
	var rootID string
	for _, root := range roots {
		if root.Path == directory {
			rootID = root.ID
			break
		}
	}
	if rootID == "" {
		root, err := a.Scan.AddRoot(ctx, directory)
		if err != nil {
			log.Printf("download scan: add %q: %v", directory, err)
			return
		}
		rootID = root.ID
	}
	for a.Scan.IsRunning(rootID) {
		time.Sleep(250 * time.Millisecond)
	}
	if _, err := a.Scan.Start(ctx, rootID); err != nil {
		log.Printf("download scan: start %q: %v", directory, err)
	}
}

func openLibrary(userData string) storage.Store {
	path := filepath.Join(userData, "library.db")
	_, statErr := os.Stat(path)
	db, err := storage.OpenSQLite(path)
	if err != nil {
		log.Printf("sqlite unavailable, using in-memory store: %v", err)
		store := storage.NewMemory()
		seedDemoLibrary(store, userData)
		return store
	}
	// An existing empty library may have been deliberately cleared.
	if os.IsNotExist(statErr) {
		seedDemoLibrary(db, userData)
	}
	return db
}

type demoTrack struct {
	slug     string
	title    string
	artist   string
	album    string
	year     int
	trackNo  int
	freq     float64
	untagged bool
}

func seedDemoLibrary(store storage.Store, userData string) {
	dir := filepath.Join(userData, "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("demo: mkdir: %v", err)
		return
	}

	specs := []demoTrack{
		{"aurora", "Aurora", "Demo Ensemble", "First Light", 2026, 1, 220, false},
		{"drift", "Drift", "Demo Ensemble", "First Light", 2026, 2, 262, false},
		{"glass", "Glass Garden", "Demo Ensemble", "First Light", 2026, 3, 330, false},
		{"harbor", "Harbor Lights", "Night Signal", "Coastal", 2025, 1, 392, false},
		{"ember", "Ember", "Night Signal", "Coastal", 2025, 2, 440, false},
		{"tide", "Tide Pool", "Night Signal", "Coastal", 2025, 3, 523, false},
		{"untitled", "神秘曲目", "", "", 0, 0, 294, true},
	}

	ctx := context.Background()
	for _, spec := range specs {
		if _, err := store.GetTrack(ctx, "demo-"+spec.slug); err == nil {
			continue
		}
		path := filepath.Join(dir, spec.slug+".wav")
		if _, err := os.Stat(path); err != nil {
			if err := writeTone(path, spec.freq); err != nil {
				log.Printf("demo: write %s: %v", path, err)
				continue
			}
		}
		info, _ := os.Stat(path)
		size := int64(0)
		if info != nil {
			size = info.Size()
		}
		status := "ok"
		if spec.untagged {
			status = "untagged"
		}
		track := domain.Track{
			ID:          "demo-" + spec.slug,
			Title:       spec.title,
			Artist:      spec.artist,
			AlbumArtist: spec.artist,
			Album:       spec.album,
			TrackNo:     spec.trackNo,
			DiscNo:      1,
			Year:        spec.year,
			Genre:       "Ambient",
			Duration:    4,
			Path:        path,
			Format:      "WAV",
			SampleRate:  48000,
			Size:        size,
			Status:      status,
			UpdatedAt:   time.Now().UTC().Format(time.RFC3339),
		}
		if err := store.UpsertTrack(ctx, track); err != nil {
			log.Printf("demo: upsert %s: %v", track.ID, err)
		}
	}
}

func writeTone(path string, freq float64) error {
	const rate = 48000
	const seconds = 4
	samples := make([]float32, rate*seconds)
	for i := range samples {
		t := float64(i) / rate
		env := math.Min(1, math.Min(t*4, (seconds-t)*4))
		if env < 0 {
			env = 0
		}
		samples[i] = float32(0.16 * env * math.Sin(2*math.Pi*freq*t))
	}
	sound := audio.NewSound(rate, 1, samples)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return sound.WriteWAV(f)
}
