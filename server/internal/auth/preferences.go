package auth

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/eva-native/massive-bomj-roulette/server/internal/api"
	"github.com/eva-native/massive-bomj-roulette/server/internal/store/db"
)

var ErrInvalidTheme = errors.New("тема — light или dark")

func preferences(raw []byte, err error) (api.Preferences, error) {
	out := api.Preferences{Theme: "dark", JudgeBadge: true, TimerHint: true}
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(raw, &out)
	return out, err
}

func (s *Service) Preferences(ctx context.Context, userID int64) (api.Preferences, error) {
	return preferences(s.store.GetPreferences(ctx, userID))
}

func (s *Service) PatchPreferences(ctx context.Context, userID int64, patch api.PreferencesPatch) (api.Preferences, error) {
	if patch.Theme != nil && *patch.Theme != "light" && *patch.Theme != "dark" {
		return api.Preferences{}, ErrInvalidTheme
	}
	raw, err := json.Marshal(patch)
	if err != nil {
		return api.Preferences{}, err
	}
	return preferences(s.store.PatchPreferences(ctx, db.PatchPreferencesParams{ID: userID, Patch: raw}))
}
