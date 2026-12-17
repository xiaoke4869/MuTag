package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadDirectory(t *testing.T) {
	root := t.TempDir()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, "Download")
	if err := os.WriteFile(filepath.Join(root, "settings.json"), []byte(`{"writePolicy":"overwrite","downloadDir":""}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := New(root)
	next := s.Get()
	if next.DownloadDir != want || next.WritePolicy != "overwrite" {
		t.Fatal(next)
	}
	next.DownloadDir = "~/我的音乐"
	if err := s.Save(next); err != nil {
		t.Fatal(err)
	}
	custom := filepath.Join(home, "我的音乐")
	if New(root).Get().DownloadDir != custom {
		t.Fatal("directory not persisted")
	}
	next.DownloadDir = "../invalid"
	if s.Save(next) == nil || s.Get().DownloadDir != custom {
		t.Fatal("relative path accepted or changed settings on error")
	}
	next.DownloadDir = ""
	if err := s.Save(next); err != nil || s.Get().DownloadDir != want {
		t.Fatal("default not restored", err)
	}
}

func TestExistingSourcesPreserved(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"providers":[{"id":"musicbrainz","enabled":false},{"id":"lrclib","enabled":true,"baseUrl":"https://example.test/api"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := New(dir)
	cfg := s.Get()
	if len(cfg.Providers) != 3 || cfg.Providers[0].Enabled || cfg.Providers[2].ID != "netease" || cfg.Providers[2].Enabled {
		t.Fatal(cfg)
	}
	cfg.Providers[2].Enabled = true
	if s.Get().Providers[2].Enabled {
		t.Fatal("unsaved provider change")
	}
	if err := s.Save(cfg); err != nil {
		t.Fatal(err)
	}
	loaded := New(dir).Get()
	if len(loaded.Providers) != 3 || !loaded.Providers[2].Enabled {
		t.Fatal(loaded)
	}
}

func TestMenuBarMotionMigration(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"menuBar":{"enabled":true,"mode":"lyrics","width":170}}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := New(dir)
	cfg := s.Get()
	m := cfg.MenuBar
	if !m.Enabled || !m.Fade || m.ScrollLong || m.Mode != "lyrics" || m.Width != 170 {
		t.Fatal("old menu settings", m)
	}
	cfg.MenuBar.ScrollLong, cfg.MenuBar.Fade = true, false
	if err := s.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if got := New(dir).Get().MenuBar; got != cfg.MenuBar {
		t.Fatal("motion preferences lost", got)
	}
}

func TestMenuBarAnimationChoicesPersist(t *testing.T) {
	s := New(t.TempDir())
	for _, effect := range []string{"none", "fade", "bounce", "focus", "slide"} {
		cfg := s.Get()
		cfg.MenuBar.Animation = effect
		cfg.MenuBar.Fade = effect == "fade"
		if err := s.Save(cfg); err != nil {
			t.Fatal(err)
		}
		got := New(filepath.Dir(s.path)).Get().MenuBar
		if got != cfg.MenuBar {
			t.Fatalf("%s settings changed after reload: %+v", effect, got)
		}
	}
	cfg := s.Get()
	cfg.MenuBar.Animation = "unknown"
	if err := s.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if s.Get().MenuBar.Animation != "fade" {
		t.Fatal("unknown animation should fall back to fade")
	}
}

func TestMenuBarLegacyMotionOff(t *testing.T) {
	dir := t.TempDir()
	data := []byte(`{"menuBar":{"enabled":true,"fade":false}}`)
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	cfg := New(dir).Get()
	if cfg.MenuBar.Fade {
		t.Fatal("loading a legacy configuration must preserve disabled motion")
	}
}

func TestHighlightPlaybackDefaultsOnForLegacySettings(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"writePolicy":"overwrite"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if !New(dir).Get().PlayHighlights {
		t.Fatal("missing preference should default to highlight playback")
	}
}

func TestHighlightPlaybackPreferencePersists(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	if !s.Get().PlayHighlights {
		t.Fatal("expected highlight playback by default")
	}
	calls := 0
	OnPlaybackChange(s, func(enabled bool) {
		if s.Get().PlayHighlights != enabled {
			t.Error("callback observed stale preference")
		}
		calls++
		if enabled {
			t.Error("unexpected value")
		}
	})
	cfg := s.Get()
	cfg.PlayHighlights = false
	if err := s.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || New(dir).Get().PlayHighlights {
		t.Fatal("not applied or persisted", calls)
	}
	if err := s.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal("unchanged preference re-applied")
	}
	cfg.PlayHighlights = true
	cfg.DownloadDir = "relative"
	if err := s.Save(cfg); err == nil {
		t.Fatal("invalid save succeeded")
	}
	if s.Get().PlayHighlights || calls != 1 {
		t.Fatal("failed save changed playback")
	}
}
