// Package play runs the game of an event: it loads the engine's snapshot from
// PostgreSQL, applies an action and saves it in one transaction, writes the
// journal and notifies live subscribers.
package play

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/eva-native/massive-bomj-roulette/server/internal/api"
	"github.com/eva-native/massive-bomj-roulette/server/internal/auth"
	"github.com/eva-native/massive-bomj-roulette/server/internal/events"
	"github.com/eva-native/massive-bomj-roulette/server/internal/game"
	"github.com/eva-native/massive-bomj-roulette/server/internal/live"
	"github.com/eva-native/massive-bomj-roulette/server/internal/store"
	"github.com/eva-native/massive-bomj-roulette/server/internal/store/db"
)

type Service struct {
	st     *store.Store
	eng    *game.Engine
	live   *live.Broker
	notify Sender
}

// Sender posts a message to an event's Discord webhook (notify.Notifier).
type Sender interface {
	Send(webhook, text string)
}

func New(st *store.Store, eng *game.Engine, broker *live.Broker) *Service {
	return &Service{st: st, eng: eng, live: broker}
}

// SetNotifier plugs in Discord notifications.
func (s *Service) SetNotifier(n Sender) { s.notify = n }

// quietKinds are journal entries not worth a Discord message.
var quietKinds = map[string]bool{"input": true}

// stateDoc is the part of game.State that is stored as a document.
type stateDoc struct {
	Turns        []*game.Turn        `json:"turns"`
	Spins        []*game.Spin        `json:"spins"`
	Items        []*game.Item        `json:"items"`
	Playthroughs []*game.Playthrough `json:"playthroughs"`
	WheelResets  []game.WheelReset   `json:"wheelResets"`
	PointGrants  []game.PointGrant   `json:"pointGrants,omitempty"`
	NextID       int64               `json:"nextId"`
	NextSeq      int64               `json:"nextSeq"`
	LegacyProofs map[int64]string    `json:"legacyProofs,omitempty"`
}

// frozenDoc keeps the final standings of a finished event: every view the
// app shows, computed once with the rules of that moment.
type frozenDoc struct {
	Leaderboard []api.LeaderboardRow     `json:"leaderboard"`
	Players     map[int64]api.PlayerView `json:"players"`
}

// activityPayload is stored with a journal entry.
type activityPayload struct {
	Spin         *api.SpinInfo     `json:"spin,omitempty"`
	PointChanges []api.PointChange `json:"pointChanges,omitempty"`
}

// session is one loaded event with the viewer.
type session struct {
	ev               db.Event
	viewer           *auth.User
	member           db.EventMember // the viewer's membership; zero if none
	st               *game.State
	names            map[game.PlayerID]api.PlayerRef
	members          map[game.PlayerID]db.ListMembersRow
	webhook          string
	frozen           *frozenDoc // final standings of a finished event
	frozenRaw        []byte     // original snapshot, for archive-only fields
	freeze           *frozenDoc // set by FinishEvent; saved with the snapshot
	q                *db.Queries
	acts             []activity
	dirty            bool             // the snapshot changed while loading (new players got turns)
	covers           map[int64]string // game id → cover link
	gameDescriptions map[int64]*string
	movieMetadata    map[int64]api.Movie
	legacyProofs     map[int64]string
	skipWrite        bool
}

type activity struct {
	actor       *int64
	kind        string
	message     string
	spin        *api.SpinInfo
	target      *int64
	outcome     *string
	delta       *int64
	changes     []api.PointChange
	afterInsert func(int64) error
}

func (ss *session) log(kind, format string, args ...any) *activity {
	var actor *int64
	if ss.viewer != nil {
		id := ss.viewer.ID
		actor = &id
	}
	ss.acts = append(ss.acts, activity{actor: actor, kind: kind, message: fmt.Sprintf(format, args...)})
	return &ss.acts[len(ss.acts)-1]
}

func (a *activity) forPlayer(id game.PlayerID, outcome game.Outcome) {
	target := int64(id)
	a.target = &target
	if outcome != game.OutcomeNone {
		value := string(outcome)
		a.outcome = &value
	}
}

func (a *activity) setPointChanges(before, after map[game.PlayerID]int) {
	if a.target != nil {
		target := game.PlayerID(*a.target)
		delta := int64(after[target] - before[target])
		a.delta = &delta
	}
	for id, old := range before {
		if delta := after[id] - old; delta != 0 {
			a.changes = append(a.changes, api.PointChange{UserID: int64(id), Delta: delta})
		}
	}
	for id, points := range after {
		if _, ok := before[id]; !ok && points != 0 {
			a.changes = append(a.changes, api.PointChange{UserID: int64(id), Delta: points})
		}
	}
	if len(a.changes) == 1 && a.target != nil && a.changes[0].UserID == *a.target {
		a.changes = nil
	}
	slices.SortFunc(a.changes, func(a, b api.PointChange) int {
		switch {
		case a.UserID < b.UserID:
			return -1
		case a.UserID > b.UserID:
			return 1
		default:
			return 0
		}
	})
}

func (ss *session) name(id game.PlayerID) string { return ss.names[id].Name }

func (ss *session) viewerID() game.PlayerID {
	if ss.viewer == nil {
		return 0
	}
	return game.PlayerID(ss.viewer.ID)
}

// load reads the event, its members, pool, settings and snapshot.
func (s *Service) load(ctx context.Context, q *db.Queries, slug string, viewer *auth.User, lock bool) (*session, error) {
	ev, err := q.GetEventBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, events.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if lock {
		if err := q.LockEvent(ctx, ev.ID); err != nil {
			return nil, err
		}
		// Read status/settings after waiting, and serialize against pool and membership writes.
		ev, err = q.GetEventForGameSubmission(ctx, slug)
		if err != nil {
			return nil, notFound(err)
		}
	}

	var settings api.EventSettings
	if len(ev.Settings) > 0 {
		if err := json.Unmarshal(ev.Settings, &settings); err != nil {
			return nil, fmt.Errorf("play: settings: %w", err)
		}
	}
	st := &game.State{Settings: toGameSettings(settings)}
	ss := &session{ev: ev, viewer: viewer, st: st, q: q, webhook: settings.WebhookURL,
		names: map[game.PlayerID]api.PlayerRef{}, members: map[game.PlayerID]db.ListMembersRow{}, covers: map[int64]string{},
		gameDescriptions: map[int64]*string{}, movieMetadata: map[int64]api.Movie{}}

	members, err := q.ListMembers(ctx, ev.ID)
	if err != nil {
		return nil, err
	}
	for _, m := range members {
		id := game.PlayerID(m.UserID)
		ss.members[id] = m
		name := m.Name
		if m.DisplayName != nil {
			name = *m.DisplayName
		}
		ss.names[id] = api.PlayerRef{ID: m.UserID, Name: name, AvatarURL: m.AvatarURL}
		if viewer != nil && m.UserID == viewer.ID {
			ss.member = db.EventMember{EventID: ev.ID, UserID: m.UserID, IsParticipant: m.IsParticipant, IsJudge: m.IsJudge}
		}
		if m.IsParticipant {
			st.Players = append(st.Players, &game.Player{ID: id, Name: name, Judge: m.IsJudge})
		} else if m.IsJudge {
			st.Judges = append(st.Judges, id)
		}
	}

	games, err := q.ListGames(ctx, ev.ID)
	if err != nil {
		return nil, err
	}
	for _, g := range games {
		ss.covers[g.ID] = g.CoverUrl
		ss.gameDescriptions[g.ID] = g.Description
		key := ""
		if g.SpecialKey != nil {
			key = *g.SpecialKey
		}
		st.Games = append(st.Games, &game.Game{ID: g.ID, Title: g.Title, AddedBy: game.PlayerID(g.AddedBy),
			HLTB: int(g.HltbHours), Rating: int(g.Rating), Year: int(g.Year), SpecialKey: key})
	}
	movies, err := q.ListMovies(ctx, ev.ID)
	if err != nil {
		return nil, err
	}
	for _, m := range movies {
		st.Movies = append(st.Movies, &game.Movie{ID: m.ID, Title: m.Title, AddedBy: game.PlayerID(m.AddedBy)})
		ss.movieMetadata[m.ID] = events.MovieView(m.ID, m.Title, m.AddedBy, m.AddedByName, m.Year, m.RatingTenths, m.PosterUrl)
	}

	row, err := q.GetEventState(ctx, ev.ID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	default:
		var doc stateDoc
		if err := json.Unmarshal(row.State, &doc); err != nil {
			return nil, fmt.Errorf("play: state: %w", err)
		}
		st.Turns, st.Spins, st.Items, st.Playthroughs = doc.Turns, doc.Spins, doc.Items, doc.Playthroughs
		st.WheelResets, st.NextID, st.NextSeq = doc.WheelResets, doc.NextID, doc.NextSeq
		st.PointGrants = doc.PointGrants
		ss.legacyProofs = doc.LegacyProofs
	}

	if err := s.addFormerPlayers(ctx, ss); err != nil {
		return nil, err
	}

	if ev.Status == events.StatusFinished {
		raw, err := q.GetFrozen(ctx, ev.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if len(raw) > 0 {
			ss.frozen = &frozenDoc{}
			if err := json.Unmarshal(raw, ss.frozen); err != nil {
				return nil, fmt.Errorf("play: frozen: %w", err)
			}
			ss.frozenRaw = raw
		}
	}

	// Participants without a turn get their first one. Only a running event
	// starts new turns.
	if ev.Status == events.StatusActive {
		for _, p := range st.Players {
			if ss.members[p.ID].IsParticipant {
				created, err := s.eng.Start(st, p.ID)
				if err != nil {
					return nil, err
				}
				ss.dirty = ss.dirty || created
			}
		}
		s.skipEmptyItemSteps(ss)
	}
	return ss, nil
}

func (s *Service) skipEmptyItemSteps(ss *session) {
	for _, p := range ss.st.Players {
		if !p.Former && s.eng.SkipEmptyItemSteps(ss.st, ss.st.CurrentTurn(p.ID)) {
			ss.dirty = true
		}
	}
}

// addFormerPlayers keeps players who left the event but have played, so
// their games still count.
func (s *Service) addFormerPlayers(ctx context.Context, ss *session) error {
	var missing []int64
	seen := map[game.PlayerID]bool{}
	for _, t := range ss.st.Turns {
		if ss.st.Player(t.Player) == nil && !seen[t.Player] {
			seen[t.Player] = true
			missing = append(missing, int64(t.Player))
		}
	}
	if len(missing) == 0 {
		return nil
	}
	users, err := ss.q.GetUsers(ctx, missing)
	if err != nil {
		return err
	}
	for _, u := range users {
		id := game.PlayerID(u.ID)
		ref, member := ss.names[id]
		if !member {
			ref = api.PlayerRef{ID: u.ID, Name: u.Name, AvatarURL: u.AvatarURL}
			ss.names[id] = ref
		}
		ss.st.Players = append(ss.st.Players, &game.Player{ID: id, Name: ref.Name, Former: true})
	}
	return nil
}

func toGameSettings(in api.EventSettings) game.Settings {
	out := game.Settings{Weights: in.Weights, Disabled: map[string]bool{}, Params: in.Params, RecordPoints: in.RecordPoints}
	for _, id := range in.Disabled {
		out.Disabled[id] = true
	}
	return out
}

func (s *Service) read(ctx context.Context, slug string, viewer *auth.User) (*session, error) {
	return s.readWith(ctx, slug, viewer, nil)
}

// readWith keeps any additional queries for a view in the same snapshot.
// Initial turns are saved separately before exposing their step IDs.
func (s *Service) readWith(ctx context.Context, slug string, viewer *auth.User, visit func(*session) error) (*session, error) {
	for {
		ss, err := s.readSnapshot(ctx, slug, viewer, visit)
		if err != nil || !ss.dirty {
			return ss, err
		}
		if err := s.write(ctx, slug, viewer, func(current *session) error {
			current.skipWrite = !current.dirty
			return nil
		}); err != nil {
			return nil, err
		}
	}
}

func (s *Service) readSnapshot(ctx context.Context, slug string, viewer *auth.User, visit func(*session) error) (*session, error) {
	tx, err := s.st.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	ss, err := s.load(ctx, s.st.WithTx(tx), slug, viewer, false)
	if err != nil {
		return nil, err
	}
	if !ss.dirty && visit != nil {
		if err := visit(ss); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	ss.q = nil // subsequent reads must go through readWith
	return ss, nil
}

// write runs fn on the locked event and saves the snapshot and journal.
func (s *Service) write(ctx context.Context, slug string, viewer *auth.User, fn func(ss *session) error) error {
	tx, err := s.st.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := s.st.WithTx(tx)

	ss, err := s.load(ctx, q, slug, viewer, true)
	if err != nil {
		return err
	}
	before := game.Totals(s.eng.Score(ss.st))
	proofs := map[int64]string{}
	for _, pt := range ss.st.Playthroughs {
		if pt.Proof != "" {
			proofs[pt.ID] = pt.Proof
		}
	}
	if err := fn(ss); err != nil {
		return engineError(err)
	}
	if ss.skipWrite {
		return nil
	}
	s.skipEmptyItemSteps(ss)
	for id, proof := range proofs {
		if ss.st.Playthrough(id) == nil {
			ss.archiveProof(id, proof)
		}
	}
	if err := ss.saveState(ctx); err != nil {
		return err
	}
	if ss.freeze != nil {
		raw, err := json.Marshal(ss.freeze)
		if err != nil {
			return err
		}
		if err := q.FreezeEvent(ctx, db.FreezeEventParams{EventID: ss.ev.ID, Frozen: raw}); err != nil {
			return err
		}
	}
	if len(ss.acts) > 0 {
		ss.acts[len(ss.acts)-1].setPointChanges(before, game.Totals(s.eng.Score(ss.st)))
	}
	for _, a := range ss.acts {
		payload, err := json.Marshal(activityPayload{Spin: a.spin, PointChanges: a.changes})
		if err != nil {
			return err
		}
		row, err := q.AddActivity(ctx, db.AddActivityParams{
			EventID: ss.ev.ID, ActorID: a.actor, Kind: a.kind, Message: a.message, Payload: payload,
			TargetUserID: a.target, Outcome: a.outcome, PointsDelta: a.delta,
		})
		if err != nil {
			return err
		}
		if a.afterInsert != nil {
			if err := a.afterInsert(row.ID); err != nil {
				return err
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	for _, a := range ss.acts {
		s.live.Publish(ss.ev.ID, live.Message{Kind: a.kind, Message: a.message})
		if s.notify != nil && ss.webhook != "" && !quietKinds[a.kind] {
			s.notify.Send(ss.webhook, a.message)
		}
	}
	if len(ss.acts) == 0 && ss.dirty {
		s.live.Publish(ss.ev.ID, live.Message{Kind: "update"})
	}
	return nil
}

func (ss *session) saveState(ctx context.Context) error {
	doc, err := json.Marshal(stateDoc{
		Turns: ss.st.Turns, Spins: ss.st.Spins, Items: ss.st.Items, Playthroughs: ss.st.Playthroughs,
		WheelResets: ss.st.WheelResets, NextID: ss.st.NextID, NextSeq: ss.st.NextSeq,
		PointGrants: ss.st.PointGrants, LegacyProofs: ss.legacyProofs,
	})
	if err != nil {
		return err
	}
	return ss.q.SaveEventState(ctx, db.SaveEventStateParams{EventID: ss.ev.ID, State: doc})
}

// engineError turns errors of an action into the service errors HTTP maps.
// Actions only call the rules engine and the permission checks below, so
// every error here is about the request, never about the database.
func engineError(err error) error {
	var ie *events.InvalidError
	switch {
	case errors.Is(err, game.ErrBadInput):
		return &events.InvalidError{Msg: err.Error()}
	case errors.Is(err, game.ErrNotJudge):
		return fmt.Errorf("%w: %s", events.ErrForbidden, err.Error())
	case errors.As(err, &ie), errors.Is(err, events.ErrNotFound), errors.Is(err, events.ErrForbidden),
		errors.Is(err, events.ErrConflict), errors.Is(err, events.ErrUnauthenticated):
		return err
	}
	// Engine sentinels and plain errors of item hooks («уже использовано»).
	return fmt.Errorf("%w: %s", events.ErrConflict, err.Error())
}

// requirePlayer checks that the viewer plays in the running event.
func requirePlayer(ss *session) error {
	if ss.viewer == nil {
		return events.ErrUnauthenticated
	}
	if !ss.member.IsParticipant {
		return fmt.Errorf("%w: сначала присоединитесь к ивенту", events.ErrForbidden)
	}
	if ss.ev.Status != events.StatusActive {
		return fmt.Errorf("%w: ивент завершён", events.ErrConflict)
	}
	return nil
}

// requireMember checks that the viewer is a participant or a judge of the running event.
func requireMember(ss *session) error {
	if ss.viewer == nil {
		return events.ErrUnauthenticated
	}
	if !ss.member.IsParticipant && !ss.member.IsJudge {
		return fmt.Errorf("%w: вы не участвуете в ивенте", events.ErrForbidden)
	}
	if ss.ev.Status != events.StatusActive {
		return fmt.Errorf("%w: ивент завершён", events.ErrConflict)
	}
	return nil
}

func requireJudge(ss *session) error {
	if ss.viewer == nil {
		return events.ErrUnauthenticated
	}
	if !ss.member.IsJudge {
		return fmt.Errorf("%w: это может только судья", events.ErrForbidden)
	}
	return nil
}

// requireJudgeAction is requireJudge for changes: a finished event is frozen.
func requireJudgeAction(ss *session) error {
	if err := requireJudge(ss); err != nil {
		return err
	}
	if ss.ev.Status != events.StatusActive {
		return fmt.Errorf("%w: ивент завершён", events.ErrConflict)
	}
	return nil
}
