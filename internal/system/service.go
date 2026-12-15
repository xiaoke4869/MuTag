package system

import (
	"runtime"

	"mutag/internal/domain"
	"mutag/internal/storage"
)

type SystemService struct {
	store      storage.Store
	version    string
	userData   string
	cache      string
	goVersion  string
	storageTag string
}

func New(store storage.Store, version, userData, cache string) *SystemService {
	return &SystemService{
		store:      store,
		version:    version,
		userData:   userData,
		cache:      cache,
		goVersion:  runtime.Version(),
		storageTag: store.Mode(),
	}
}

func (s *SystemService) Info() domain.SystemInfo {
	return domain.SystemInfo{
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		GoVersion:  s.goVersion,
		AppVersion: s.version,
		Storage:    s.storageTag,
		UserData:   s.userData,
		Cache:      s.cache,
	}
}
