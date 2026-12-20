package play

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/eva-native/massive-bomj-roulette/server/internal/api"
	"github.com/eva-native/massive-bomj-roulette/server/internal/auth"
	"github.com/eva-native/massive-bomj-roulette/server/internal/events"
	"github.com/eva-native/massive-bomj-roulette/server/internal/game"
	"github.com/eva-native/massive-bomj-roulette/server/internal/store/db"
)

var grantRequestID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (s *Service) GrantPoints(ctx context.Context, slug string, viewer *auth.User, req api.GrantPointsRequest) error {
	return s.write(ctx, slug, viewer, func(ss *session) error {
		if err := requireJudge(ss); err != nil {
			return err
		}
		grant := game.PointGrant{
			RequestID: strings.ToLower(req.RequestID), Judge: ss.viewerID(), Player: game.PlayerID(req.TargetUserID),
			Points: req.Points, Reason: strings.TrimSpace(req.Reason),
		}
		for _, prior := range ss.st.PointGrants {
			if prior.RequestID == grant.RequestID {
				if prior != grant {
					return fmt.Errorf("%w: этот UUID уже использован для другого начисления", events.ErrConflict)
				}
				ss.skipWrite = true
				return nil
			}
		}
		if err := requireJudgeAction(ss); err != nil {
			return err
		}
		switch {
		case !grantRequestID.MatchString(grant.RequestID) || grant.Player <= 0:
			return &events.InvalidError{Msg: "укажите получателя и UUID запроса"}
		case grant.Points < 1 || grant.Points > api.MaxPointGrant:
			return &events.InvalidError{Msg: fmt.Sprintf("очки: от 1 до %d", api.MaxPointGrant)}
		case grant.Reason == "" || utf8.RuneCountInString(grant.Reason) > 500 || strings.ContainsRune(grant.Reason, 0):
			return &events.InvalidError{Msg: "укажите причину начисления (до 500 символов)"}
		}
		member, exists := ss.members[grant.Player]
		if !exists {
			return events.ErrNotFound
		}
		if !member.IsParticipant {
			return fmt.Errorf("%w: очки можно начислить только участнику", events.ErrConflict)
		}
		ss.st.PointGrants = append(ss.st.PointGrants, grant)
		entry := ss.log("grant_points", "Судья %s начисляет %s %+d очк.: %s", ss.name(grant.Judge), ss.name(grant.Player), grant.Points, grant.Reason)
		entry.forPlayer(grant.Player, game.OutcomeNone)
		return nil
	})
}

func (s *Service) GrantItem(ctx context.Context, slug string, viewer *auth.User, req api.GrantItemRequest) (api.GrantItemResponse, bool, error) {
	var out api.GrantItemResponse
	created := false
	req.RequestID = strings.ToLower(req.RequestID)
	req.Reason = strings.TrimSpace(req.Reason)
	var storageErr error
	err := s.write(ctx, slug, viewer, func(ss *session) error {
		if err := requireJudge(ss); err != nil {
			return err
		}
		if !grantRequestID.MatchString(req.RequestID) || req.TargetUserID <= 0 {
			return &events.InvalidError{Msg: "укажите получателя и UUID запроса"}
		}
		prior, err := ss.q.GetGrant(ctx, db.GetGrantParams{EventID: ss.ev.ID, RequestID: req.RequestID})
		switch {
		case err == nil:
			var original api.GrantItemRequest
			if storageErr = json.Unmarshal(prior.Request, &original); storageErr != nil {
				return storageErr
			}
			if prior.ActorID != viewer.ID || original != req {
				return fmt.Errorf("%w: этот UUID уже использован для другой выдачи", events.ErrConflict)
			}
			ss.skipWrite = true
			storageErr = json.Unmarshal(prior.Response, &out)
			return storageErr
		case !errors.Is(err, pgx.ErrNoRows):
			storageErr = err
			return err
		}
		if err := requireJudgeAction(ss); err != nil {
			return err
		}
		if n := utf8.RuneCountInString(req.Reason); n == 0 || n > 500 {
			return &events.InvalidError{Msg: "укажите причину выдачи (до 500 символов)"}
		}
		if strings.ContainsRune(req.Reason, 0) {
			return &events.InvalidError{Msg: "причина выдачи не должна содержать нулевой символ"}
		}
		target := game.PlayerID(req.TargetUserID)
		member, exists := ss.members[target]
		if !exists {
			return events.ErrNotFound
		}
		if !member.IsParticipant {
			return fmt.Errorf("%w: предмет можно выдать только участнику", events.ErrConflict)
		}
		if s.def(req.DefID) == nil {
			return events.ErrNotFound
		}
		item, err := s.eng.GrantItem(ss.st, ss.viewerID(), target, req.DefID)
		if err != nil {
			return err
		}
		out.Item = s.itemView(ss, item, nil)
		created = true
		entry := ss.log("grant_item", "Судья %s выдаёт «%s»: %s", ss.name(ss.viewerID()), out.Item.Name, ss.name(target))
		entry.forPlayer(target, game.OutcomeNone)
		entry.afterInsert = func(activityID int64) error {
			out.ActivityID = activityID
			request, err := json.Marshal(req)
			if err != nil {
				return err
			}
			response, err := json.Marshal(out)
			if err != nil {
				return err
			}
			return ss.q.SaveGrant(ctx, db.SaveGrantParams{
				EventID: ss.ev.ID, RequestID: req.RequestID, ActorID: viewer.ID, Request: request, Response: response,
			})
		}
		return nil
	})
	if storageErr != nil {
		err = storageErr
	}
	return out, created, err
}
