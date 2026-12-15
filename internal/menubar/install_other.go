//go:build !darwin || ios

package menubar

import (
	"mutag/internal/domain"
	"mutag/internal/settings"
	"mutag/internal/tags"
)

func Install(*settings.SettingsService, *tags.TagsService, func() domain.PlayerState, func(string)) func() {
	return func() {}
}
