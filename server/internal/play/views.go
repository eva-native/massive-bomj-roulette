package play

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"sort"

	"github.com/eva-native/massive-bomj-roulette/server/internal/api"
	"github.com/eva-native/massive-bomj-roulette/server/internal/game"
)

var wheelNames = map[game.WheelKind]string{
	game.WheelItems: "колесо предметов",
	game.WheelDrops: "колесо дебаффов",
	game.WheelGames: "колесо игр",
	game.WheelMovie: "киноколесо",
}

var sourceLabels = map[string]string{
	game.SourceCompletion:  "Прохождение",
	game.SourceSpeed:       "Скорость",
	game.SourceRecord:      "Рекорд",
	game.SourceDropPenalty: "Дроп",
	game.SourceAdjustment:  "Судейская поправка",
	game.SourcePointGrant:  "Очки от судьи",
}

var useLabels = map[game.UseMode]string{
	game.UsePlaythrough:       "Применить к игре",
	game.UseAfterSpin:         "Перекрутить",
	game.UseInsteadOfGameSpin: "Выбрать игру самому",
	game.UseOffer:             "Воспользоваться",
	game.UseAnytime:           "Использовать",
}

func (s *Service) def(id string) *game.Def { return s.eng.Catalog().Def(id) }

func (s *Service) gameTitle(ss *session, id int64) string {
	if g := ss.st.Game(id); g != nil {
		return g.Title
	}
	return "?"
}

// playerView builds everything about one player for the viewer.
func (s *Service) playerView(ss *session, p game.PlayerID) api.PlayerView {
	entries := s.eng.Score(ss.st)
	v := api.PlayerView{
		Player:  ss.names[p],
		Pocket:  []api.ItemView{},
		History: []api.PlaythroughView{},
		Entries: []api.PointEntry{},
	}
	for _, e := range entries {
		if e.Player != p {
			continue
		}
		v.Points += e.Points
		v.Entries = append(v.Entries, s.pointEntry(ss, e))
	}

	t := ss.st.CurrentTurn(p)
	if t != nil {
		tv := s.turnView(ss, t, entries)
		v.Turn = &tv
		v.CanAct = ss.viewerID() == p && ss.member.IsParticipant && ss.ev.Status == "active" && tv.Current != nil
	}
	for _, it := range ss.st.Items {
		if it.Player == p && it.Placement == game.PlacePocket {
			v.Pocket = append(v.Pocket, s.itemView(ss, it, nil))
		}
	}
	for i := len(ss.st.Playthroughs) - 1; i >= 0; i-- {
		pt := ss.st.Playthroughs[i]
		if pt.Player == p && pt.Outcome != game.OutcomeNone && (t == nil || pt.ID != t.Playthrough) {
			v.History = append(v.History, s.playthroughView(ss, pt, entries))
		}
	}
	return v
}

func (s *Service) pointEntry(ss *session, e game.Entry) api.PointEntry {
	pe := api.PointEntry{Points: e.Points, Label: sourceLabels[e.Source]}
	if pt := ss.st.Playthrough(e.Playthrough); pt != nil {
		pe.Game = s.gameTitle(ss, pt.Game)
	}
	if e.Item != 0 {
		if it := ss.st.Item(e.Item); it != nil {
			if d := s.def(it.DefID); d != nil {
				pe.Label = d.Name
			}
		}
	}
	if pe.Label == "" {
		pe.Label = e.Source
	}
	if e.From != 0 {
		pe.From = ss.name(e.From)
	}
	return pe
}

func (s *Service) turnView(ss *session, t *game.Turn, entries []game.Entry) api.TurnView {
	tv := api.TurnView{ID: t.ID, Reason: string(t.Reason), Steps: []api.StepView{}, Items: []api.ItemView{}}
	for _, other := range ss.st.Turns {
		if other.Player == t.Player {
			tv.Number++
		}
		if other == t {
			break
		}
	}
	cur := s.eng.CurrentStep(ss.st, t)
	if sp := s.eng.PendingReceipt(ss.st, t); sp != nil {
		picked := sp.Picked()
		tv.Receipt = &api.ItemReceipt{SpinID: sp.ID, Item: s.sectorView(picked), Concept: s.def(picked.DefID).Concept}
		cur = nil
	}
	for _, st := range t.Steps {
		if !st.Done && !s.eng.StepAvailable(ss.st, t, st) {
			continue
		}
		sv := s.stepView(ss, t, st)
		tv.Steps = append(tv.Steps, sv)
		if st == cur {
			c := sv
			tv.Current = &c
			if sv.Kind == string(game.StepChooseGame) && len(c.Options) == 0 {
				tv.Waiting = "Нет доступных игр для выбора: пополните пул или попросите судью проверить ход"
			}
		}
	}

	if pt := ss.st.Playthrough(t.Playthrough); pt != nil {
		pv := s.playthroughView(ss, pt, entries)
		// What each outcome would bring, for the player's own form only.
		if ss.viewerID() == pt.Player && ss.ev.Status == "active" {
			if p, ok := s.eng.PreviewOutcome(ss.st, pt.ID); ok {
				pv.Preview = &api.OutcomePreview{Dropped: p.Dropped, CompletedAtHLTB: p.CompletedAtHLTB}
			}
		}
		tv.Playthrough = &pv
		if pt.Outcome != game.OutcomeNone && !pt.Confirmed {
			tv.Waiting = "Итог ждёт подтверждения судьи"
		}
	}

	if cur != nil && tv.Current != nil && isSpin(game.StepKind(tv.Current.Kind)) {
		tv.PrivateGamePool = tv.Current.Kind == string(game.StepSpinGame) && s.eng.HasPrivateGamePool(ss.st, t)
		kind, sectors, err := s.eng.Wheel(ss.st, t.Player, cur.ID)
		if err != nil {
			if tv.PrivateGamePool {
				tv.Waiting = "В закрытом пуле нет доступных игр. Попросите судью пополнить его."
			} else {
				tv.Waiting = emptyWheelHint(kind, cur.Kind)
			}
		} else {
			wv, _ := s.wheelView(kind, sectors, cur.ID)
			tv.Wheel = &wv
		}
	}

	for _, it := range ss.st.Items {
		if it.Player != t.Player || it.Placement == game.PlaceVoided || it.Placement == game.PlacePocket {
			continue
		}
		onGame := t.Playthrough != 0 && slices.Contains(it.Chain, t.Playthrough)
		inTurn := it.TurnID == t.ID && (it.Placement == game.PlacePending || it.Placement == game.PlaceUsed)
		if onGame || inTurn {
			tv.Items = append(tv.Items, s.itemView(ss, it, t))
		}
	}
	return tv
}

// wheelView shows an engine wheel. The engine lists sectors in catalog order,
// so items of one kind stand in a block; the view shuffles them (issue #11).
// The order depends only on the step, so the wheel before the spin and the
// spinning one look the same, and every new spin gets a new order. It is only
// a picture: the result is picked by the engine. pos[i] is where engine
// sector i stands in the view.
func (s *Service) wheelView(kind game.WheelKind, sectors []game.Sector, stepID int64) (wv api.WheelView, pos []int) {
	order := wheelOrder(stepID, len(sectors))
	wv = api.WheelView{Kind: string(kind), Sectors: make([]api.Sector, len(sectors))}
	pos = make([]int, len(sectors))
	for v, i := range order {
		wv.Sectors[v] = s.sectorView(sectors[i])
		pos[i] = v
	}
	return wv, pos
}

// wheelOrder is the order of n sectors on the wheel of a step.
func wheelOrder(stepID int64, n int) []int {
	return rand.New(rand.NewPCG(uint64(stepID), wheelSalt)).Perm(n)
}

// wheelSalt is the second half of the shuffle seed; any constant will do.
const wheelSalt = 0x6d6272

func (s *Service) sectorView(sec game.Sector) api.Sector {
	if sec.Private {
		return api.Sector{Label: "Скрытая игра", Weight: sec.Weight}
	}
	out := api.Sector{Label: sec.Label, Weight: sec.Weight}
	if d := s.def(sec.DefID); d != nil {
		out.Kind, out.DefID = string(d.Kind), d.ID
	}
	return out
}

func isSpin(k game.StepKind) bool {
	return k == game.StepSpinItems || k == game.StepSpinDrop || k == game.StepSpinGame || k == game.StepSpinMovie
}

func emptyWheelHint(_ game.WheelKind, step game.StepKind) string {
	switch step {
	case game.StepSpinGame:
		return "Колесо игр пустое: добавьте игры в пул"
	case game.StepSpinMovie:
		return "Киноколесо пустое: добавьте фильмы"
	default:
		return "Колесо пустое: судья выключил все предметы"
	}
}

func (s *Service) stepView(ss *session, t *game.Turn, st *game.Step) api.StepView {
	kind := s.eng.StepKind(ss.st, t, st)
	sv := api.StepView{ID: st.ID, Kind: string(kind), Done: st.Done, Options: []api.Option{}}
	if st.CreatedBy != 0 {
		if it := ss.st.Item(st.CreatedBy); it != nil {
			if d := s.def(it.DefID); d != nil {
				sv.AddedBy = d.Name
			}
		}
	}
	if st.Done {
		switch kind {
		case game.StepSpinItems, game.StepSpinDrop, game.StepChooseItem:
			if it := ss.st.Item(st.Result); it != nil {
				if d := s.def(it.DefID); d != nil {
					sv.Result = d.Name
				}
			}
		case game.StepSpinGame, game.StepChooseGame:
			sv.Result = s.gameTitle(ss, st.Result)
		case game.StepSpinMovie:
			if m := ss.st.Movie(st.Result); m != nil {
				sv.Result = m.Title
			}
		case game.StepChoosePlayer:
			sv.Result = ss.name(game.PlayerID(st.Result))
		case game.StepChooseDeal:
			sv.Result = "Отказался от сделки"
		}
	}
	switch kind {
	case game.StepChooseItem:
		available := s.eng.ItemOptions(ss.st, t, st)
		for i, id := range st.ItemChoices {
			if available[int64(i+1)] != id {
				continue
			}
			sv.Options = append(sv.Options, api.Option{ID: int64(i + 1), Label: s.def(id).Name})
		}
	case game.StepChooseGame:
		options := st.Options
		if !st.Done {
			options = s.eng.GameChoiceOptions(ss.st, t, st)
		}
		for _, id := range options {
			sv.Options = append(sv.Options, api.Option{ID: id, Label: s.gameTitle(ss, id)})
		}
	case game.StepChoosePlayer:
		for _, p := range ss.st.Players {
			if p.ID != t.Player && ss.members[p.ID].IsParticipant {
				sv.Options = append(sv.Options, api.Option{ID: int64(p.ID), Label: p.Name})
			}
		}
	case game.StepChooseDeal:
		sv.Options = []api.Option{{ID: game.DealApply, Label: "Применить"}, {ID: game.DealDecline, Label: "Отказаться"}}
	case game.StepWatchMovie:
		if movie := s.eng.MovieForStep(ss.st, t, st); movie.ID != 0 {
			meta := movieView(ss, movie.ID, movie.Title)
			sv.Movie = &meta
		}
	}
	return sv
}

func movieView(ss *session, id int64, title string) api.Movie {
	meta := ss.movieMetadata[id]
	meta.ID = id
	if meta.Title == "" {
		meta.Title = title
	}
	return meta
}

func movieReviewView(ss *session, it *game.Item, step *game.Step) *api.MovieReview {
	report := it.MovieReport
	if report == nil {
		return nil
	}
	if !it.Confirmed && !ss.member.IsJudge && ss.viewerID() != it.Player {
		return nil
	}
	return &api.MovieReview{
		StepID: step.ID, Movie: movieView(ss, report.Movie, report.Title), Rating: report.Rating,
		Review: report.Review, Rejected: it.Rejected, RejectReason: it.RejectReason,
	}
}

func (s *Service) playthroughView(ss *session, pt *game.Playthrough, entries []game.Entry) api.PlaythroughView {
	v := api.PlaythroughView{
		ID: pt.ID, GameID: pt.Game, Game: s.gameTitle(ss, pt.Game),
		Outcome: string(pt.Outcome), Hours: pt.Hours, Review: pt.Review, Confirmed: pt.Confirmed, Rejected: pt.Rejected, RejectReason: pt.RejectReason,
		Rating: pt.Rating, Points: game.PlaythroughPoints(entries, pt),
	}
	if g := ss.st.Game(pt.Game); g != nil {
		v.HLTBHours = g.HLTB
		v.BasePoints = game.BasePoints(*g)
		v.CoverURL = ss.covers[g.ID]
		v.CatalogRating = &g.Rating
	}
	if pt.EffectsSnapshot != nil {
		v.Effects = make([]api.ReportEffect, 0, len(pt.EffectsSnapshot))
		for _, effect := range pt.EffectsSnapshot {
			concept := effect.Concept
			if def := s.def(effect.DefID); concept == "" && def != nil {
				concept = def.Concept
			}
			v.Effects = append(v.Effects, api.ReportEffect{
				ItemID: effect.ItemID, DefID: effect.DefID, Name: effect.Name, Kind: string(effect.Kind), Blocked: effect.Blocked, Concept: concept,
			})
		}
	}
	for _, it := range ss.st.Items {
		if it.MovieReport == nil || it.Placement == game.PlaceVoided || it.Player != pt.Player {
			continue
		}
		if origin, step := game.MovieReportStep(ss.st, it); step != nil && origin.Playthrough == pt.ID {
			if report := movieReviewView(ss, it, step); report != nil {
				v.MovieReviews = append(v.MovieReviews, *report)
			}
		}
	}
	return v
}

// itemView describes an item; t is the turn it is shown in (nil for the pocket).
func (s *Service) itemView(ss *session, it *game.Item, t *game.Turn) api.ItemView {
	d := s.def(it.DefID)
	v := api.ItemView{
		ID: it.ID, DefID: it.DefID, Placement: string(it.Placement), Fields: []api.FieldView{},
		Confirmed: it.Confirmed, Rejected: it.Rejected, RejectReason: it.RejectReason, Blocked: s.eng.Blocked(ss.st, it.ID),
	}
	if d == nil {
		v.Name = it.DefID
		return v
	}
	v.Name, v.Concept, v.Kind, v.NeedsConfirm = d.Name, d.Concept, string(d.Kind), d.NeedsConfirm
	v.Note = s.eng.Note(ss.st, it.ID)
	v.Locked = s.eng.InputLocked(ss.st, it.ID)
	if origin, step := game.MovieReportStep(ss.st, it); step != nil {
		if origin == t {
			v.MovieReview = movieReviewView(ss, it, step)
		}
	} else {
		for _, f := range d.Input {
			v.Fields = append(v.Fields, api.FieldView{
				Name: f.Name, Label: f.Label, Type: string(f.Type), By: string(f.By), Optional: f.Optional, Value: it.Input[f.Name],
			})
		}
	}
	if d.Lifetime > 1 && t != nil && t.Playthrough != 0 {
		if i := slices.Index(it.Chain, t.Playthrough); i >= 0 {
			v.Status = fmt.Sprintf("%d из %d", i+1, d.Lifetime)
		}
	}
	if d.Use != game.UseNone && it.Placement != game.PlaceUsed {
		v.UseLabel = useLabels[d.Use]
		if err := s.eng.CanUse(ss.st, it.Player, it.ID); err != nil {
			v.UseHint = err.Error()
		} else {
			v.CanUse = true
		}
	}
	return v
}

func (s *Service) leaderboard(ss *session) []api.LeaderboardRow {
	entries := s.eng.Score(ss.st)
	totals := game.Totals(entries)
	rows := make([]api.LeaderboardRow, 0, len(ss.st.Players))
	for _, p := range ss.st.Players {
		if m := ss.members[p.ID]; m.IsJudge && !m.IsParticipant {
			continue
		}
		row := api.LeaderboardRow{Player: ss.names[p.ID], Points: totals[p.ID]}
		ratingSum := 0
		for _, pt := range ss.st.Playthroughs {
			if pt.Player != p.ID {
				continue
			}
			if pt.Confirmed && pt.Rating != nil && (pt.Outcome == game.OutcomeCompleted || pt.Outcome == game.OutcomeDropped) {
				ratingSum += *pt.Rating
				row.RatingCount++
			}
			switch {
			case pt.Confirmed && pt.Outcome == game.OutcomeCompleted:
				row.Completed++
			case pt.Confirmed && pt.Outcome == game.OutcomeDropped:
				row.Dropped++
			case pt.Outcome == game.OutcomeNone:
				row.Playing = s.gameTitle(ss, pt.Game)
			}
		}
		if row.RatingCount > 0 {
			average := float64(ratingSum) / float64(row.RatingCount)
			row.AverageRating = &average
		}
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Points != rows[j].Points {
			return rows[i].Points > rows[j].Points
		}
		return rows[i].Player.Name < rows[j].Player.Name
	})
	return rows
}

// queue lists what waits for a judge: finished games and items to confirm
// or to fill in.
func (s *Service) queue(ss *session) []api.QueueEntry {
	entries := s.eng.Score(ss.st)
	totals := game.Totals(entries)
	out := []api.QueueEntry{}
	for _, pt := range ss.st.Playthroughs {
		if pt.Outcome == game.OutcomeNone || pt.Confirmed {
			continue
		}
		pv := s.playthroughView(ss, pt, entries)
		entry := api.QueueEntry{
			Kind: "playthrough", ID: pt.ID, Player: ss.names[pt.Player], Title: pv.Game, Playthrough: &pv, Game: pv.Game,
			Revision: &pt.Revision,
		}
		if scored, err := s.eng.PreviewConfirmation(ss.st, ss.viewerID(), pt.ID); err == nil {
			entry.ScorePreview = &api.ScorePreview{
				PlaythroughPoints: game.PlaythroughPoints(scored, pt),
				PlayerPointsDelta: game.Totals(scored)[pt.Player] - totals[pt.Player],
			}
		}
		out = append(out, entry)
	}
	for _, it := range ss.st.Items {
		d := s.def(it.DefID)
		if d == nil || it.Placement == game.PlaceVoided || it.Placement == game.PlacePocket || it.Confirmed || it.Rejected {
			continue
		}
		judgeField := slices.ContainsFunc(d.Input, func(f game.Field) bool { return f.By == game.RoleJudge })
		if !d.NeedsConfirm && !judgeField {
			continue
		}
		// Nothing to check until the player has filled their part.
		if !game.PlayerFieldsFilled(d, it) {
			continue
		}
		turn := ss.st.Turn(it.TurnID)
		var playthroughID int64
		if origin, step := game.MovieReportStep(ss.st, it); step != nil {
			turn, playthroughID = origin, origin.Playthrough
		} else if len(it.Chain) > 0 {
			playthroughID = it.Chain[len(it.Chain)-1]
		}
		iv := s.itemView(ss, it, turn)
		e := api.QueueEntry{Kind: "item", ID: it.ID, Player: ss.names[it.Player], Title: d.Name, Item: &iv}
		if pt := ss.st.Playthrough(playthroughID); pt != nil {
			e.Game = s.gameTitle(ss, pt.Game)
		}
		out = append(out, e)
	}
	return out
}
