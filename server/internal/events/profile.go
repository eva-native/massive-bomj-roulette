package events

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eva-native/massive-bomj-roulette/server/internal/api"
	"github.com/eva-native/massive-bomj-roulette/server/internal/auth"
	"github.com/eva-native/massive-bomj-roulette/server/internal/store/db"
)

func JournalLocation(zone string) (*time.Location, error) {
	if zone == "" {
		zone = api.DefaultJournalTimeZone
	}
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "Local" {
		return nil, invalid("укажите часовой пояс IANA, например Europe/Moscow")
	}
	return loc, nil
}

func (s *Service) UpdateMemberProfile(ctx context.Context, u *auth.User, slug string, req api.UpdateMemberProfileRequest) (api.Member, error) {
	var out api.Member
	if u == nil {
		return out, ErrUnauthenticated
	}
	var eventID int64
	err := s.inTx(ctx, func(q *db.Queries) error {
		ev, member, err := lockedMembership(ctx, q, slug, u)
		if err != nil {
			return err
		}
		if member.EventID == 0 {
			return ErrForbidden
		}
		if ev.Status != StatusActive {
			return ErrConflict
		}
		var name *string
		if err := json.Unmarshal(req.DisplayName, &name); err != nil {
			return invalid("укажите никнейм или null для сброса")
		}
		if name != nil {
			clean := strings.TrimSpace(*name)
			if clean == "" || utf8.RuneCountInString(clean) > 76 || strings.ContainsRune(clean, 0) {
				return invalid("никнейм: от 1 до 76 символов")
			}
			name = &clean
		}
		eventID = ev.ID
		row, err := q.SetMemberDisplayName(ctx, db.SetMemberDisplayNameParams{EventID: eventID, UserID: u.ID, DisplayName: name})
		if err != nil {
			return err
		}
		out = api.Member{
			UserID: u.ID, Name: u.Name, AvatarURL: u.AvatarURL, DisplayName: row.DisplayName,
			IsParticipant: row.IsParticipant, IsJudge: row.IsJudge,
		}
		return nil
	})
	if err == nil {
		s.publishUpdate(eventID)
	}
	return out, err
}
