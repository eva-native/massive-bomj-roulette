package play

import (
	"context"
	"encoding/json"

	"github.com/eva-native/massive-bomj-roulette/server/internal/auth"
	"github.com/eva-native/massive-bomj-roulette/server/internal/game"
	"github.com/eva-native/massive-bomj-roulette/server/internal/live"
	"github.com/eva-native/massive-bomj-roulette/server/internal/store/db"
)

// TrackPoints records the score change of a settings or catalog edit in the
// caller's transaction. The caller already holds the event row lock.
func (s *Service) TrackPoints(ctx context.Context, q *db.Queries, slug string, actor *auth.User) (func(string, string) error, error) {
	old, err := s.load(ctx, q, slug, actor, false)
	if err != nil {
		return nil, err
	}
	before := game.Totals(s.eng.Score(old.st))
	return func(kind, message string) error {
		current, err := s.load(ctx, q, slug, actor, false)
		if err != nil {
			return err
		}
		if kind == "settings" && current.dirty {
			if err := current.saveState(ctx); err != nil {
				return err
			}
		}
		entry := activity{}
		entry.setPointChanges(before, game.Totals(s.eng.Score(current.st)))
		if len(entry.changes) == 0 {
			return nil
		}
		payload, err := json.Marshal(activityPayload{PointChanges: entry.changes})
		if err != nil {
			return err
		}
		_, err = q.AddActivity(ctx, db.AddActivityParams{EventID: current.ev.ID, ActorID: &actor.ID, Kind: kind, Message: message, Payload: payload})
		return err
	}, nil
}

func (s *Service) PublishUpdate(eventID int64) {
	s.live.Publish(eventID, live.Message{Kind: "update"})
}
