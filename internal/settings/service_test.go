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
	want := filepath.Join(home, "Downloads", "MuTag")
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
