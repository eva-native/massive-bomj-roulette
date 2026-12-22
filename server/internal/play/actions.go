package play

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/eva-native/massive-bomj-roulette/server/internal/api"
	"github.com/eva-native/massive-bomj-roulette/server/internal/auth"
	"github.com/eva-native/massive-bomj-roulette/server/internal/events"
	"github.com/eva-native/massive-bomj-roulette/server/internal/game"
	"github.com/eva-native/massive-bomj-roulette/server/internal/live"
	"github.com/eva-native/massive-bomj-roulette/server/internal/store/db"
)

// Player returns a player's view of the event.
func (s *Service) Player(ctx context.Context, slug string, viewer *auth.User, playerID int64) (api.PlayerView, error) {
	ss, err := s.read(ctx, slug, viewer)
	if err != nil {
		return api.PlayerView{}, err
	}
	if ss.frozen != nil {
		v, ok := ss.frozen.Players[playerID]
		if !ok {
			return api.PlayerView{}, events.ErrNotFound
		}
		return v, nil
	}
	if ss.st.Player(game.PlayerID(playerID)) == nil {
		return api.PlayerView{}, events.ErrNotFound
	}
	return s.playerView(ss, game.PlayerID(playerID)), nil
}

// act runs an action of the viewer as a player and returns their new view.
func (s *Service) act(ctx context.Context, slug string, viewer *auth.User, fn func(ss *session, me game.PlayerID) error) (api.PlayerView, error) {
	err := s.write(ctx, slug, viewer, func(ss *session) error {
		if err := requirePlayer(ss); err != nil {
			return err
		}
		return fn(ss, ss.viewerID())
	})
	if err != nil {
		return api.PlayerView{}, err
	}
	return s.Player(ctx, slug, viewer, viewer.ID)
}

// Spin spins the wheel of the viewer's current step.
func (s *Service) Spin(ctx context.Context, slug string, viewer *auth.User, stepID int64) (api.SpinResult, error) {
	var res api.SpinResult
	view, err := s.act(ctx, slug, viewer, func(ss *session, me game.PlayerID) error {
		sp, err := s.eng.Spin(ss.st, me, stepID)
		if err != nil {
			return err
		}
		sp.AwaitingReceipt = sp.Wheel == game.WheelItems || sp.Wheel == game.WheelDrops
		var pos []int
		res.Wheel, pos = s.wheelView(sp.Wheel, sp.Sectors, stepID)
		res.Result, res.Label = pos[sp.Result], sp.Picked().Label
		entry := ss.log("spin", "%s крутит %s: %s", ss.name(me), wheelNames[sp.Wheel], res.Label)
		entry.forPlayer(me, game.OutcomeNone)
		entry.spin = &api.SpinInfo{Player: ss.name(me), Wheel: res.Wheel, Result: res.Result, Label: res.Label}
		return nil
	})
	res.View = view
	return res, err
}

func (s *Service) AcknowledgeSpin(ctx context.Context, slug string, viewer *auth.User, spinID int64) (api.PlayerView, error) {
	return s.act(ctx, slug, viewer, func(ss *session, me game.PlayerID) error {
		if err := s.eng.AcknowledgeSpin(ss.st, me, spinID); err != nil {
			return err
		}
		ss.dirty = true
		return nil
	})
}

func (s *Service) WatchMovie(ctx context.Context, slug string, viewer *auth.User, stepID int64, req api.WatchMovieRequest) (api.PlayerView, error) {
	review, err := cleanReview(req.Review)
	if err != nil {
		return api.PlayerView{}, err
	}
	return s.act(ctx, slug, viewer, func(ss *session, me game.PlayerID) error {
		if err := s.eng.WatchMovie(ss.st, me, stepID, req.Rating, review); err != nil {
			return err
		}
		ss.dirty = true
		return nil
	})
}

// Choose completes a choice step (a participant or a game).
func (s *Service) Choose(ctx context.Context, slug string, viewer *auth.User, stepID, choice int64) (api.PlayerView, error) {
	return s.act(ctx, slug, viewer, func(ss *session, me game.PlayerID) error {
		t := ss.st.CurrentTurn(me)
		cur := s.eng.CurrentStep(ss.st, t)
		if err := s.eng.Choose(ss.st, me, stepID, choice); err != nil {
			return err
		}
		switch cur.Kind {
		case game.StepChooseItem:
			ss.log("choose", "%s выбирает предмет: %s", ss.name(me), s.def(ss.st.Item(cur.Result).DefID).Name).forPlayer(me, game.OutcomeNone)
		case game.StepChoosePlayer:
			ss.log("choose", "%s выбирает участника: %s", ss.name(me), ss.name(game.PlayerID(choice))).forPlayer(me, game.OutcomeNone)
		case game.StepChooseGame:
			ss.log("choose", "%s выбирает игру: %s", ss.name(me), s.gameTitle(ss, choice)).forPlayer(me, game.OutcomeNone)
		case game.StepChooseDeal:
			message := "%s отказывается от «Сделки с пиксельным дьяволом»"
			if choice == game.DealApply {
				message = "%s применяет «Сделку с пиксельным дьяволом»"
			}
			ss.log("choose", message, ss.name(me)).forPlayer(me, game.OutcomeNone)
		}
		return nil
	})
}

// Finish records the outcome of the viewer's current game.
func (s *Service) Finish(ctx context.Context, slug string, viewer *auth.User, stepID int64, req api.FinishRequest) (api.PlayerView, error) {
	if outcome := game.Outcome(req.Outcome); req.Rating == nil && (outcome == game.OutcomeCompleted || outcome == game.OutcomeDropped) {
		return api.PlayerView{}, &events.InvalidError{Msg: "поставьте игре оценку от 1 до 10"}
	}
	if req.Rating != nil && (*req.Rating < 1 || *req.Rating > 10 || game.Outcome(req.Outcome) == game.OutcomeTech) {
		return api.PlayerView{}, &events.InvalidError{Msg: "оценка — от 1 до 10, без оценки для тех. дропа"}
	}
	review, err := cleanReview(req.Review)
	if err != nil {
		return api.PlayerView{}, err
	}
	if review == "" && game.Outcome(req.Outcome) != game.OutcomeTech {
		return api.PlayerView{}, &events.InvalidError{Msg: "напишите обзор игры"}
	}
	return s.act(ctx, slug, viewer, func(ss *session, me game.PlayerID) error {
		if err := s.eng.FinishGame(ss.st, me, stepID, game.Outcome(req.Outcome), req.Hours); err != nil {
			return err
		}
		pt := ss.st.Playthrough(ss.st.CurrentTurn(me).Playthrough)
		if err := s.checkReviewMinimum(ss.st, pt, review); err != nil {
			return err
		}
		pt.Review = review
		pt.Rating = req.Rating
		pt.EffectsSnapshot = s.eng.SnapshotEffects(ss.st, pt)
		title := s.gameTitle(ss, pt.Game)
		switch game.Outcome(req.Outcome) {
		case game.OutcomeCompleted:
			ss.log("finish", "%s прошёл «%s» за %s", ss.name(me), title, formatHours(req.Hours))
		case game.OutcomeTech:
			ss.log("finish", "%s просит тех. дроп «%s»", ss.name(me), title)
		default:
			ss.log("finish", "%s дропнул «%s»", ss.name(me), title)
		}
		ss.acts[len(ss.acts)-1].forPlayer(me, pt.Outcome)
		return nil
	})
}

// formatHours writes hours as «25 ч 30 мин 12 с», leaving out zero parts.
func formatHours(h float64) string {
	total := int64(math.Round(h * 3600))
	hh, mm, ss := total/3600, total/60%60, total%60
	var parts []string
	if hh > 0 {
		parts = append(parts, fmt.Sprintf("%d ч", hh))
	}
	if mm > 0 {
		parts = append(parts, fmt.Sprintf("%d мин", mm))
	}
	if ss > 0 || len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("%d с", ss))
	}
	return strings.Join(parts, " ")
}

func (s *Service) checkReviewMinimum(st *game.State, pt *game.Playthrough, review string) error {
	if pt.Outcome == game.OutcomeTech || len(strings.Fields(review)) >= 300 {
		return nil
	}
	for _, it := range st.Items {
		if it.DefID == "game_journalist" && it.Placement != game.PlaceVoided && slices.Contains(it.Chain, pt.ID) && !s.eng.Blocked(st, it.ID) {
			return &events.InvalidError{Msg: "для «Игрожура» нужен обзор минимум на 300 слов"}
		}
	}
	return nil
}

func cleanReview(s string) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > api.MaxReview {
		return "", &events.InvalidError{Msg: fmt.Sprintf("обзор не длиннее %d символов", api.MaxReview)}
	}
	return s, nil
}

// Use uses one of the viewer's items.
func (s *Service) Use(ctx context.Context, slug string, viewer *auth.User, itemID int64) (api.PlayerView, error) {
	return s.act(ctx, slug, viewer, func(ss *session, me game.PlayerID) error {
		it := ss.st.Item(itemID)
		if err := s.eng.Use(ss.st, me, itemID); err != nil {
			return err
		}
		ss.log("use", "%s применяет «%s»", ss.name(me), s.def(it.DefID).Name).forPlayer(me, game.OutcomeNone)
		return nil
	})
}

// Input submits the owner's fields in their role as player.
func (s *Service) Input(ctx context.Context, slug string, viewer *auth.User, itemID int64, values map[string]any) error {
	return s.itemInput(ctx, slug, viewer, itemID, values, false)
}

// EditItemInput is an explicit judge action.
func (s *Service) EditItemInput(ctx context.Context, slug string, viewer *auth.User, itemID int64, values map[string]any) error {
	return s.itemInput(ctx, slug, viewer, itemID, values, true)
}

func (s *Service) itemInput(ctx context.Context, slug string, viewer *auth.User, itemID int64, values map[string]any, asJudge bool) error {
	require, set := requirePlayer, s.eng.SetInput
	if asJudge {
		require, set = requireJudgeAction, s.eng.EditItemInput
	}
	return s.write(ctx, slug, viewer, func(ss *session) error {
		if err := require(ss); err != nil {
			return err
		}
		it := ss.st.Item(itemID)
		if it == nil {
			return events.ErrNotFound
		}
		if err := set(ss.st, ss.viewerID(), itemID, values); err != nil {
			return err
		}
		if !asJudge {
			ss.log("input", "%s заполняет «%s»", ss.name(it.Player), s.def(it.DefID).Name)
		} else {
			ss.log("input", "Судья %s заполняет «%s» у %s", ss.name(ss.viewerID()), s.def(it.DefID).Name, ss.name(it.Player))
		}
		ss.acts[len(ss.acts)-1].forPlayer(it.Player, game.OutcomeNone)
		return nil
	})
}

// ConfirmGame is a judge's decision on a finished game.
func (s *Service) ConfirmGame(ctx context.Context, slug string, viewer *auth.User, playthroughID int64, accept bool, reason string) error {
	return s.ConfirmPlaythrough(ctx, slug, viewer, playthroughID, api.ConfirmPlaythroughRequest{Accept: accept, Reason: reason})
}

func (s *Service) ConfirmPlaythrough(ctx context.Context, slug string, viewer *auth.User, playthroughID int64, req api.ConfirmPlaythroughRequest) error {
	return s.write(ctx, slug, viewer, func(ss *session) error {
		if err := requireJudgeAction(ss); err != nil {
			return err
		}
		pt := ss.st.Playthrough(playthroughID)
		if pt == nil {
			return events.ErrNotFound
		}
		if req.Revision != nil && *req.Revision != pt.Revision {
			return fmt.Errorf("%w: заявка изменилась, обновите очередь", events.ErrConflict)
		}
		reason := strings.TrimSpace(req.Reason)
		if strings.ContainsRune(reason, 0) {
			return &events.InvalidError{Msg: "причина не должна содержать нулевой символ"}
		}
		if req.PointsOverride != nil {
			switch {
			case !req.Accept || pt.Outcome == game.OutcomeTech:
				return &events.InvalidError{Msg: "поправка доступна только при подтверждении обычного итога"}
			case *req.PointsOverride < -api.MaxPointsOverride || *req.PointsOverride > api.MaxPointsOverride:
				return &events.InvalidError{Msg: "очки: от −1000 до +1000"}
			case reason == "":
				return &events.InvalidError{Msg: "укажите причину поправки"}
			case req.Revision == nil:
				return &events.InvalidError{Msg: "для поправки нужна версия заявки из очереди"}
			}
		}
		player, title := ss.name(pt.Player), s.gameTitle(ss, pt.Game)
		outcome, accept := pt.Outcome, req.Accept
		if err := s.eng.ConfirmGame(ss.st, ss.viewerID(), playthroughID, accept, reason); err != nil {
			return err
		}
		if req.PointsOverride != nil {
			automatic := game.PlaythroughPoints(s.eng.Score(ss.st), pt)
			pt.Adjustment = &game.ScoreAdjustment{
				AutomaticPoints: automatic, OverridePoints: *req.PointsOverride, Delta: *req.PointsOverride - automatic,
				ActorUserID: ss.viewerID(), Reason: reason, At: time.Now().UTC().Format(time.RFC3339),
			}
		}
		switch {
		case accept && ss.viewerID() == pt.Player:
			outcome := "прохождение"
			if pt.Outcome == game.OutcomeDropped {
				outcome = "дроп"
			}
			if pt.Outcome == game.OutcomeTech {
				outcome = "тех. дроп"
			}
			ss.log("confirm", "Судья %s подтверждает свой итог (%s): «%s»", ss.name(ss.viewerID()), outcome, title)
		case accept && pt.Outcome == game.OutcomeTech:
			ss.log("confirm", "Судья %s подтверждает тех. дроп: %s — «%s»", ss.name(ss.viewerID()), player, title)
		case accept:
			ss.log("confirm", "Судья %s подтверждает: %s — «%s»", ss.name(ss.viewerID()), player, title)
		default:
			suffix := ""
			if pt.RejectReason != "" {
				suffix = ": " + pt.RejectReason
			}
			ss.log("reject", "Судья %s отклоняет итог: %s — «%s»%s", ss.name(ss.viewerID()), player, title, suffix)
		}
		if pt.Adjustment != nil {
			ss.acts[len(ss.acts)-1].message += fmt.Sprintf(" (судейская поправка: %+d)", pt.Adjustment.Delta)
		}
		ss.acts[len(ss.acts)-1].forPlayer(pt.Player, outcome)
		return nil
	})
}

// ConfirmItem is a judge's decision on an item's result.
func (s *Service) ConfirmItem(ctx context.Context, slug string, viewer *auth.User, itemID int64, accept bool, reason string) error {
	return s.write(ctx, slug, viewer, func(ss *session) error {
		if err := requireJudgeAction(ss); err != nil {
			return err
		}
		it := ss.st.Item(itemID)
		if it == nil {
			return events.ErrNotFound
		}
		if err := s.eng.ConfirmItem(ss.st, ss.viewerID(), itemID, accept, reason); err != nil {
			return err
		}
		verb := "подтверждает"
		if !accept {
			verb = "отклоняет"
		}
		suffix := ""
		if !accept && it.RejectReason != "" {
			suffix = ": " + it.RejectReason
		}
		ss.log("confirm_item", "Судья %s %s «%s» у %s%s", ss.name(ss.viewerID()), verb, s.def(it.DefID).Name, ss.name(it.Player), suffix).forPlayer(it.Player, game.OutcomeNone)
		return nil
	})
}

// FinishEvent ends the event and freezes its standings: from now on every view
// comes from the frozen copy, so later rule or code changes never touch it.
// Judges only.
func (s *Service) FinishEvent(ctx context.Context, slug string, viewer *auth.User) error {
	return s.write(ctx, slug, viewer, func(ss *session) error {
		if err := requireJudgeAction(ss); err != nil {
			return err
		}
		fz := &frozenDoc{Leaderboard: s.leaderboard(ss), Players: map[int64]api.PlayerView{}}
		// The frozen views will be public, even though a judge initiated the action.
		public := *ss
		public.viewer, public.member = nil, db.EventMember{}
		for _, p := range ss.st.Players {
			v := s.playerView(&public, p.ID)
			v.CanAct = false
			if v.Turn != nil {
				v.Turn.Waiting = "Ивент завершён"
				v.Turn.Wheel = nil
				for i := range v.Turn.Items {
					v.Turn.Items[i].CanUse, v.Turn.Items[i].UseHint = false, ""
				}
			}
			for i := range v.Pocket {
				v.Pocket[i].CanUse, v.Pocket[i].UseHint = false, ""
			}
			fz.Players[int64(p.ID)] = v
		}
		ss.freeze = fz
		if err := ss.q.SetEventStatus(ctx, db.SetEventStatusParams{ID: ss.ev.ID, Status: events.StatusFinished}); err != nil {
			return err
		}
		winner := "никто не набрал очков"
		if len(fz.Leaderboard) > 0 {
			winner = fmt.Sprintf("победитель — %s (%d)", fz.Leaderboard[0].Player.Name, fz.Leaderboard[0].Points)
		}
		ss.log("finish_event", "Судья %s завершает ивент: %s", ss.name(ss.viewerID()), winner)
		return nil
	})
}

// MarkRulesVersion records the catalog version in every running event and
// notes in their journal when the rules changed since the last start.
// Points are always computed with the current rules anyway.
func (s *Service) MarkRulesVersion(ctx context.Context, version string) error {
	rows, err := s.st.ListActiveEvents(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.RulesVersion == version {
			continue
		}
		if r.RulesVersion != "" {
			const msg = "Правила обновлены: очки пересчитаны по новой версии"
			if _, err := s.st.AddActivity(ctx, db.AddActivityParams{EventID: r.ID, Kind: "rules", Message: msg, Payload: []byte("{}")}); err != nil {
				return err
			}
			s.live.Publish(r.ID, live.Message{Kind: "rules", Message: msg})
		}
		if err := s.st.SetRulesVersion(ctx, db.SetRulesVersionParams{ID: r.ID, RulesVersion: version}); err != nil {
			return err
		}
	}
	return nil
}

// exportDoc is everything about an event, for archives and backups of a
// single event. The webhook secret is left out.
type exportDoc struct {
	ExportedAt  time.Time            `json:"exportedAt"`
	Event       exportEvent          `json:"event"`
	Members     []db.ListMembersRow  `json:"members"`
	Games       []exportGame         `json:"games"`
	Movies      []exportMovie        `json:"movies"`
	State       stateDoc             `json:"state"`
	Leaderboard []api.LeaderboardRow `json:"leaderboard"`
	Activity    []api.ActivityEntry  `json:"activity"`
	Grants      []exportGrant        `json:"grants"`
}

type exportGame struct {
	*game.Game
	Description *string `json:"description"`
}

type exportMovie struct {
	*game.Movie
	Year      *int32   `json:"year"`
	Rating    *float64 `json:"rating"`
	PosterURL string   `json:"posterUrl,omitempty"`
}

type exportGrant struct {
	ActorUserID int64           `json:"actorUserId"`
	Request     json.RawMessage `json:"request"`
	Response    json.RawMessage `json:"response"`
}

func (ss *session) archiveProof(id int64, proof string) {
	if ss.legacyProofs == nil {
		ss.legacyProofs = map[int64]string{}
	}
	ss.legacyProofs[id] = proof
}

func (ss *session) readFrozenProofs(raw []byte) error {
	type report struct {
		ID    int64
		Proof string
	}
	var old struct {
		Players map[int64]struct {
			Turn    *struct{ Playthrough *report }
			History []report
		}
	}
	if err := json.Unmarshal(raw, &old); err != nil {
		return fmt.Errorf("play: frozen proof: %w", err)
	}
	proofs := make(map[int64]bool)
	for _, pt := range ss.st.Playthroughs {
		if pt.Proof != "" {
			proofs[pt.ID] = true
		}
	}
	archive := func(r report) {
		if r.Proof != "" && !proofs[r.ID] {
			ss.archiveProof(r.ID, r.Proof)
		}
	}
	for _, v := range old.Players {
		if v.Turn != nil && v.Turn.Playthrough != nil {
			archive(*v.Turn.Playthrough)
		}
		for _, pt := range v.History {
			archive(pt)
		}
	}
	return nil
}

type exportEvent struct {
	Slug         string            `json:"slug"`
	Title        string            `json:"title"`
	Status       string            `json:"status"`
	RulesVersion string            `json:"rulesVersion"`
	Settings     api.EventSettings `json:"settings"`
}

// Export returns the whole event as JSON. Judges only.
func (s *Service) Export(ctx context.Context, slug string, viewer *auth.User) ([]byte, error) {
	var doc exportDoc
	_, err := s.readWith(ctx, slug, viewer, func(ss *session) error {
		var err error
		doc, err = s.exportSnapshot(ctx, ss)
		return err
	})
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(doc, "", "  ")
}

func (s *Service) exportSnapshot(ctx context.Context, ss *session) (exportDoc, error) {
	if err := requireJudge(ss); err != nil {
		return exportDoc{}, err
	}
	if len(ss.frozenRaw) > 0 {
		if err := ss.readFrozenProofs(ss.frozenRaw); err != nil {
			return exportDoc{}, err
		}
	}
	settings, err := events.DecodeSettings(ss.ev.Settings)
	if err != nil {
		return exportDoc{}, err
	}
	settings.WebhookURL = ""
	acts, err := listActivity(ctx, ss.q, ss.ev.ID, maxExportActivity, nil)
	if err != nil {
		return exportDoc{}, err
	}
	doc := exportDoc{
		ExportedAt: time.Now().In(events.Moscow),
		Event:      exportEvent{Slug: ss.ev.Slug, Title: ss.ev.Title, Status: ss.ev.Status, RulesVersion: ss.ev.RulesVersion, Settings: settings},
		State: stateDoc{Turns: ss.st.Turns, Spins: ss.st.Spins, Items: ss.st.Items, Playthroughs: ss.st.Playthroughs,
			WheelResets: ss.st.WheelResets, PointGrants: ss.st.PointGrants, NextID: ss.st.NextID, NextSeq: ss.st.NextSeq, LegacyProofs: ss.legacyProofs},
		Activity: acts,
		Grants:   []exportGrant{},
	}
	for _, g := range ss.st.Games {
		doc.Games = append(doc.Games, exportGame{Game: g, Description: ss.gameDescriptions[g.ID]})
	}
	for _, movie := range ss.st.Movies {
		meta := ss.movieMetadata[movie.ID]
		doc.Movies = append(doc.Movies, exportMovie{Movie: movie, Year: meta.Year, Rating: meta.Rating, PosterURL: meta.PosterURL})
	}
	grants, err := ss.q.ListGrants(ctx, ss.ev.ID)
	if err != nil {
		return exportDoc{}, err
	}
	for _, grant := range grants {
		doc.Grants = append(doc.Grants, exportGrant{ActorUserID: grant.ActorID, Request: grant.Request, Response: grant.Response})
	}
	for _, m := range ss.members {
		doc.Members = append(doc.Members, m)
	}
	if ss.frozen != nil {
		doc.Leaderboard = ss.frozen.Leaderboard
	} else {
		doc.Leaderboard = s.leaderboard(ss)
	}
	return doc, nil
}

const maxExportActivity = 1_000_000

var stepNames = map[game.StepKind]string{
	game.StepSpinItems:    "колесо предметов",
	game.StepSpinDrop:     "колесо дебаффов",
	game.StepChoosePlayer: "выбор участника",
	game.StepSpinGame:     "колесо игр",
	game.StepChooseItem:   "выбор предмета",
	game.StepChooseGame:   "выбор игры",
	game.StepSpinMovie:    "киноколесо",
	game.StepChooseDeal:   "решение по Сделке",
	game.StepWatchMovie:   "просмотр фильма",
	game.StepPlay:         "итог игры",
}

// UndoStep lets a judge take back a player's last step in the current turn.
func (s *Service) UndoStep(ctx context.Context, slug string, viewer *auth.User, playerID int64) error {
	return s.write(ctx, slug, viewer, func(ss *session) error {
		if err := requireJudgeAction(ss); err != nil {
			return err
		}
		p := game.PlayerID(playerID)
		if ss.st.Player(p) == nil {
			return events.ErrNotFound
		}
		st, err := s.eng.UndoLastStep(ss.st, ss.viewerID(), p)
		if err != nil {
			return err
		}
		ss.log("undo", "Судья %s отменяет последний шаг у %s: %s", ss.name(ss.viewerID()), ss.name(p), stepNames[st.Kind]).forPlayer(p, game.OutcomeNone)
		return nil
	})
}

// EditReview changes only the owner's review, including after judge confirmation.
func (s *Service) EditReview(ctx context.Context, slug string, viewer *auth.User, playthroughID int64, req api.EditReviewRequest) error {
	review, err := cleanReview(req.Review)
	if err != nil {
		return err
	}
	return s.write(ctx, slug, viewer, func(ss *session) error {
		if err := requirePlayer(ss); err != nil {
			return err
		}
		pt := ss.st.Playthrough(playthroughID)
		if pt == nil {
			return events.ErrNotFound
		}
		if pt.Player != ss.viewerID() {
			return events.ErrForbidden
		}
		if pt.Outcome == game.OutcomeNone {
			return fmt.Errorf("%w: игра ещё не завершена", events.ErrConflict)
		}
		if review == "" && pt.Outcome != game.OutcomeTech {
			return &events.InvalidError{Msg: "напишите обзор игры"}
		}
		if err := s.checkReviewMinimum(ss.st, pt, review); err != nil {
			return err
		}
		if pt.Review != review {
			pt.Review = review
			ss.st.ReviseReport(pt)
		}
		ss.log("review", "%s исправляет обзор «%s»", ss.name(ss.viewerID()), s.gameTitle(ss, pt.Game)).forPlayer(pt.Player, pt.Outcome)
		return nil
	})
}

// EditPlaythrough lets a judge correct the hours and review of a finished game.
// The review may be left empty here: games finished before reviews were required have none.
func (s *Service) EditPlaythrough(ctx context.Context, slug string, viewer *auth.User, playthroughID int64, req api.EditPlaythroughRequest) error {
	review, err := cleanReview(req.Review)
	if err != nil {
		return err
	}
	return s.write(ctx, slug, viewer, func(ss *session) error {
		if err := requireJudgeAction(ss); err != nil {
			return err
		}
		pt := ss.st.Playthrough(playthroughID)
		if pt == nil {
			return events.ErrNotFound
		}
		hoursChanged := pt.Hours != req.Hours
		if err := s.eng.EditPlaythrough(ss.st, ss.viewerID(), playthroughID, req.Hours); err != nil {
			return err
		}
		if err := s.checkReviewMinimum(ss.st, pt, review); err != nil {
			return err
		}
		if hoursChanged || pt.Review != review {
			pt.Review = review
			ss.st.ReviseReport(pt)
		}
		ss.log("edit", "Судья %s исправляет «%s» у %s: %s", ss.name(ss.viewerID()), s.gameTitle(ss, pt.Game), ss.name(pt.Player), formatHours(req.Hours)).forPlayer(pt.Player, pt.Outcome)
		return nil
	})
}

func (s *Service) Leaderboard(ctx context.Context, slug string, viewer *auth.User) ([]api.LeaderboardRow, error) {
	ss, err := s.read(ctx, slug, viewer)
	if err != nil {
		return nil, err
	}
	if ss.frozen != nil {
		return ss.frozen.Leaderboard, nil
	}
	return s.leaderboard(ss), nil
}

// Queue lists what waits for a judge. Judges only.
func (s *Service) Queue(ctx context.Context, slug string, viewer *auth.User) ([]api.QueueEntry, error) {
	out := []api.QueueEntry{}
	_, err := s.readWith(ctx, slug, viewer, func(ss *session) error {
		if err := requireJudge(ss); err != nil {
			return err
		}
		if ss.frozen != nil {
			return nil
		}
		totals, err := ss.q.PlayTimeTotals(ctx, ss.ev.ID)
		if err != nil {
			return err
		}
		byPt := map[int64]int64{}
		for _, t := range totals {
			byPt[t.PlaythroughID] = t.TotalMs
		}
		out = s.queue(ss)
		for _, e := range out {
			if e.Playthrough != nil {
				e.Playthrough.TimerMs = byPt[e.Playthrough.ID]
			}
		}
		return nil
	})
	return out, err
}

func (s *Service) Activity(ctx context.Context, slug string, limit int) ([]api.ActivityEntry, error) {
	return s.ActivityPage(ctx, slug, limit, nil)
}

func (s *Service) ActivityPage(ctx context.Context, slug string, limit int, beforeID *int64) ([]api.ActivityEntry, error) {
	ev, err := s.st.GetEventBySlug(ctx, slug)
	if err != nil {
		return nil, notFound(err)
	}
	return listActivity(ctx, s.st.Queries, ev.ID, limit, beforeID)
}

func listActivity(ctx context.Context, q *db.Queries, eventID int64, limit int, beforeID *int64) ([]api.ActivityEntry, error) {
	if limit <= 0 || limit > 200 && limit != maxExportActivity {
		limit = 50
	}
	rows, err := q.ListActivity(ctx, db.ListActivityParams{EventID: eventID, Limit: int32(limit), BeforeID: beforeID})
	if err != nil {
		return nil, err
	}
	out := make([]api.ActivityEntry, 0, len(rows))
	for _, r := range rows {
		e := api.ActivityEntry{
			ID: r.ID, Kind: r.Kind, Message: r.Message, ActorName: r.ActorName, CreatedAt: r.CreatedAt.Format(time.RFC3339),
			ActorUserID: r.ActorID, TargetUserID: r.TargetUserID, Outcome: r.Outcome, PointsDelta: r.PointsDelta,
		}
		var p activityPayload
		if json.Unmarshal(r.Payload, &p) == nil {
			e.Spin = p.Spin
			e.PointChanges = p.PointChanges
		}
		out = append(out, e)
	}
	return out, nil
}

func (s *Service) ActivityStats(ctx context.Context, slug, date string) (api.ActivityStats, error) {
	ev, err := s.st.GetEventBySlug(ctx, slug)
	if err != nil {
		return api.ActivityStats{}, notFound(err)
	}
	loc := events.Moscow
	if date == "" {
		date = time.Now().In(loc).Format(time.DateOnly)
	}
	// Parse the date without normalizing nonexistent local midnights.
	day, err := time.Parse(time.DateOnly, date)
	if err != nil || day.Year() == 0 {
		return api.ActivityStats{}, &events.InvalidError{Msg: "дата должна быть в формате ГГГГ-ММ-ДД"}
	}
	starts, ends := journalDayRanges(day, loc)
	if len(starts) == 0 {
		return api.ActivityStats{Date: date, TimeZone: loc.String()}, nil
	}
	count, err := s.st.CountActivity(ctx, db.CountActivityParams{
		EventID: ev.ID, RangeStarts: starts, RangeEnds: ends,
	})
	return api.ActivityStats{Date: date, TimeZone: loc.String(), Count: count}, err
}

// journalDayRanges intersects the local calendar date with each constant-offset
// interval. Some dates never occur, and a rollback across midnight can split a
// date into disjoint ranges. Use the same timezone data as the default date.
func journalDayRanges(day time.Time, loc *time.Location) (starts, ends []time.Time) {
	nextDay := day.AddDate(0, 0, 1)
	limit := nextDay.AddDate(0, 0, 1)
	for at := day.AddDate(0, 0, -1); at.Before(limit); {
		local := at.In(loc)
		_, offset := local.Zone()
		_, until := local.ZoneBounds()
		if !until.IsZero() && !until.After(at) {
			// Projected rules can report the end of a 365-day year on
			// December 31 of a leap year, after its last transition.
			until = time.Date(at.Year()+1, time.January, 1, 0, 0, 0, 0, time.UTC)
		}
		if until.IsZero() || until.After(limit) {
			until = limit
		}
		start := day.Add(-time.Duration(offset) * time.Second)
		end := nextDay.Add(-time.Duration(offset) * time.Second)
		if at.After(start) {
			start = at
		}
		if until.Before(end) {
			end = until
		}
		if start.Before(end) {
			starts = append(starts, start)
			ends = append(ends, end)
		}
		at = until.UTC()
	}
	return starts, ends
}

// EventID resolves a slug for live subscriptions.
func (s *Service) EventID(ctx context.Context, slug string) (int64, error) {
	ev, err := s.st.GetEventBySlug(ctx, slug)
	if err != nil {
		return 0, notFound(err)
	}
	return ev.ID, nil
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return events.ErrNotFound
	}
	return err
}

// gameInUse protects game history and choices the player can still make.
func (s *Service) gameInUse(st *game.State, gameID int64) bool {
	for _, pt := range st.Playthroughs {
		if pt.Game == gameID {
			return true
		}
	}
	for _, sp := range st.Spins {
		if sp.Wheel == game.WheelGames && !sp.Voided && sp.Picked().ID == gameID {
			return true
		}
	}
	for _, player := range st.Players {
		if turn := st.CurrentTurn(player.ID); turn != nil {
			for _, step := range turn.Steps {
				if step.Kind == game.StepChooseGame && !step.Done && slices.Contains(s.eng.GameChoiceOptions(st, turn, step), gameID) {
					return true
				}
			}
		}
	}
	return false
}

// GameInUse lets the events service check whether a game can be deleted.
func (s *Service) GameInUse(ctx context.Context, q *db.Queries, slug string, gameID int64) (bool, error) {
	ss, err := s.load(ctx, q, slug, nil, false)
	if err != nil {
		return false, err
	}
	return s.gameInUse(ss.st, gameID), nil
}
