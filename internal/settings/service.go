package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"mutag/internal/domain"
)

type SettingsService struct {
	mu   sync.RWMutex
	path string
	cur  domain.AppSettings
}

func New(userDataDir string) *SettingsService {
	s := &SettingsService{path: filepath.Join(userDataDir, "settings.json")}
	s.cur = defaults()
	s.load()
	return s
}

func downloadDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = "~/Downloads/MuTag"
	}
	if strings.HasPrefix(dir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, dir[2:])
	}
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("请选择下载目录或输入绝对路径")
	}
	return filepath.Clean(dir), nil
}

func defaults() domain.AppSettings {
	dir, _ := downloadDir("")
	return domain.AppSettings{
		DownloadDir: dir,
		Providers: []domain.ProviderSetting{
			{ID: "musicbrainz", Name: "MusicBrainz", Enabled: true, BaseURL: "https://musicbrainz.org/ws/2"},
			{ID: "coverart", Name: "Cover Art Archive", Enabled: true, BaseURL: "https://coverartarchive.org"},
			{ID: "netease", Name: "网易云音乐（实验）", BaseURL: "https://music.163.com/api"},
			{ID: "lrclib", Name: "LRCLIB", Enabled: true, BaseURL: "https://lrclib.net/api"},
		},
		WritePolicy:    "fill-empty",
		ID3Version:     "2.3",
		CoverMaxSize:   1200,
		WriteLRC:       true,
		Concurrency:    4,
		AutoApplyScore: 0.92,
	}
}

func (s *SettingsService) load() {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var loaded domain.AppSettings
	if json.Unmarshal(data, &loaded) == nil {
		dir, err := downloadDir(loaded.DownloadDir)
		if err != nil {
			dir = s.cur.DownloadDir
		}
		loaded.DownloadDir = dir
		for _, p := range s.cur.Providers {
			if p.ID == "netease" && !slices.ContainsFunc(loaded.Providers, func(old domain.ProviderSetting) bool { return old.ID == p.ID }) {
				loaded.Providers = append(loaded.Providers, p)
			}
		}
		s.cur = loaded
	}
}

func (s *SettingsService) Get() domain.AppSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := s.cur
	out.Providers = slices.Clone(out.Providers)
	return out
}

func (s *SettingsService) Save(next domain.AppSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if next.Concurrency <= 0 {
		next.Concurrency = 4
	}
	if next.CoverMaxSize <= 0 {
		next.CoverMaxSize = 1200
	}
	dir, err := downloadDir(next.DownloadDir)
	if err != nil {
		return err
	}
	next.DownloadDir = dir
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(s.path, data, 0o600); err != nil {
		return err
	}
	next.Providers = slices.Clone(next.Providers)
	s.cur = next
	return nil
}
