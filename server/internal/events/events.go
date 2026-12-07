// Package events manages events, their members and the pools of games and
// movies. It owns who may do what; HTTP handlers stay thin.
package events

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/eva-native/massive-bomj-roulette/server/internal/api"
	"github.com/eva-native/massive-bomj-roulette/server/internal/auth"
	"github.com/eva-native/massive-bomj-roulette/server/internal/game"
	"github.com/eva-native/massive-bomj-roulette/server/internal/notify"
	"github.com/eva-native/massive-bomj-roulette/server/internal/store"
	"github.com/eva-native/massive-bomj-roulette/server/internal/store/db"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrUnauthenticated = errors.New("not logged in")
	ErrForbidden       = errors.New("forbidden")
	ErrConflict        = errors.New("conflict")
)

// InvalidError is a validation error with a message for the user.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return e.Msg }

func invalid(format string, args ...any) error {
	return &InvalidError{Msg: fmt.Sprintf(format, args...)}
}

const (
	StatusActive   = "active"
	StatusFinished = "finished"

	defaultStartSpins = 3
	maxTitleLen       = 100
	maxGameTitleLen   = 200
)

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$`)

type Service struct {
	st    *store.Store
	cat   *game.Catalog
	usage GameUsage
}

// GameUsage tells whether a game was already spun or played; such games
// cannot be deleted without breaking the history.
type GameUsage interface {
	GameInUse(ctx context.Context, q *db.Queries, slug string, gameID int64) (bool, error)
	TrackPoints(ctx context.Context, q *db.Queries, slug string, actor *auth.User) (func(kind, message string) error, error)
	PublishUpdate(eventID int64)
}

func New(st *store.Store, cat *game.Catalog) *Service {
	return &Service{st: st, cat: cat}
}

// SetGameUsage plugs in the check used before deleting games.
func (s *Service) SetGameUsage(u GameUsage) { s.usage = u }

// event loads an event with the user's membership (zero value if none).
func (s *Service) event(ctx context.Context, slug string, u *auth.User) (db.Event, db.EventMember, error) {
	ev, err := s.st.GetEventBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Event{}, db.EventMember{}, ErrNotFound
	}
	if err != nil {
		return db.Event{}, db.EventMember{}, err
	}
	var m db.EventMember
	if u != nil {
		m, err = s.st.GetMember(ctx, db.GetMemberParams{EventID: ev.ID, UserID: u.ID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return db.Event{}, db.EventMember{}, err
		}
	}
	return ev, m, nil
}

// judgeEvent loads an active event for a judge's administrative action.
func judgeEvent(ctx context.Context, q *db.Queries, slug string, u *auth.User) (db.Event, error) {
	if u == nil {
		return db.Event{}, ErrUnauthenticated
	}
	ev, m, err := lockedMembership(ctx, q, slug, u)
	if err != nil {
		return db.Event{}, err
	}
	if !m.IsJudge {
		return db.Event{}, ErrForbidden
	}
	if ev.Status != StatusActive {
		return db.Event{}, fmt.Errorf("%w: ивент завершён", ErrConflict)
	}
	return ev, nil
}

// lockedMembership uses the same event row lock as pool and play mutations.
func lockedMembership(ctx context.Context, q *db.Queries, slug string, u *auth.User) (db.Event, db.EventMember, error) {
	ev, err := q.GetEventForGameSubmission(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Event{}, db.EventMember{}, ErrNotFound
	}
	if err != nil {
		return db.Event{}, db.EventMember{}, err
	}
	member, err := q.GetMember(ctx, db.GetMemberParams{EventID: ev.ID, UserID: u.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return ev, member, err
}

func (s *Service) publishUpdate(eventID int64) {
	if s.usage != nil {
		s.usage.PublishUpdate(eventID)
	}
}

func (s *Service) trackPoints(ctx context.Context, q *db.Queries, slug string, u *auth.User) (func(string, string) error, error) {
	if s.usage == nil {
		return func(string, string) error { return nil }, nil
	}
	return s.usage.TrackPoints(ctx, q, slug, u)
}

// --- events -------------------------------------------------------------------

func (s *Service) List(ctx context.Context, u *auth.User) ([]api.EventSummary, error) {
	var uid int64
	if u != nil {
		uid = u.ID
	}
	rows, err := s.st.ListEvents(ctx, uid)
	if err != nil {
		return nil, err
	}
	out := make([]api.EventSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, api.EventSummary{
			Slug: r.Slug, Title: r.Title, Status: r.Status, Participants: int(r.Participants),
			IsParticipant: r.IsParticipant, IsJudge: r.IsJudge,
		})
	}
	return out, nil
}

// Create makes a new event; the creator becomes its judge. Admins only.
func (s *Service) Create(ctx context.Context, u *auth.User, req api.CreateEventRequest) (api.EventDetail, error) {
	if u == nil {
		return api.EventDetail{}, ErrUnauthenticated
	}
	if !u.IsAdmin {
		return api.EventDetail{}, ErrForbidden
	}
	title, err := cleanTitle(req.Title, maxTitleLen)
	if err != nil {
		return api.EventDetail{}, err
	}
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if !slugRe.MatchString(slug) {
		return api.EventDetail{}, invalid("адрес: 3–40 символов, латиница, цифры и дефис, без дефиса по краям")
	}
	settings, _ := json.Marshal(api.EventSettings{StartSpins: defaultStartSpins})

	err = s.inTx(ctx, func(q *db.Queries) error {
		ev, err := q.CreateEvent(ctx, db.CreateEventParams{
			Slug: slug, Title: title, Settings: settings, CreatedBy: u.ID, RulesVersion: s.cat.Fingerprint(),
		})
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: адрес «%s» уже занят", ErrConflict, slug)
		}
		if err != nil {
			return err
		}
		if _, err := q.UpsertMember(ctx, db.UpsertMemberParams{EventID: ev.ID, UserID: u.ID, IsJudge: true}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return api.EventDetail{}, err
	}
	return s.Get(ctx, slug, u)
}

func (s *Service) Get(ctx context.Context, slug string, u *auth.User) (api.EventDetail, error) {
	ev, m, err := s.event(ctx, slug, u)
	if err != nil {
		return api.EventDetail{}, err
	}
	settings, err := decodeSettings(ev.Settings)
	if err != nil {
		return api.EventDetail{}, err
	}
	if !m.IsJudge {
		settings.WebhookURL, settings.InviteCode = "", ""
	}
	rows, err := s.st.ListMembers(ctx, ev.ID)
	if err != nil {
		return api.EventDetail{}, err
	}
	d := api.EventDetail{Slug: ev.Slug, Title: ev.Title, Status: ev.Status, Settings: settings, Members: []api.Member{}}
	for _, r := range rows {
		d.Members = append(d.Members, api.Member{
			UserID: r.UserID, Name: r.Name, AvatarURL: r.AvatarURL, IsParticipant: r.IsParticipant, IsJudge: r.IsJudge, DisplayName: r.DisplayName,
		})
	}
	// A member without roles is shown in the list but acts as a visitor.
	if m.IsParticipant || m.IsJudge {
		d.Me = &api.Membership{IsParticipant: m.IsParticipant, IsJudge: m.IsJudge}
	}
	return d, nil
}

// Update changes the title and/or settings. Judges only.
func (s *Service) Update(ctx context.Context, u *auth.User, slug string, req api.UpdateEventRequest) (api.EventDetail, error) {
	var eventID int64
	err := s.inTx(ctx, func(q *db.Queries) error {
		ev, err := judgeEvent(ctx, q, slug, u)
		if err != nil {
			return err
		}
		eventID = ev.ID
		title, settings := ev.Title, ev.Settings
		if req.Title != nil {
			if title, err = cleanTitle(*req.Title, maxTitleLen); err != nil {
				return err
			}
		}
		if req.Settings == nil {
			_, err := q.UpdateEvent(ctx, db.UpdateEventParams{ID: ev.ID, Title: title, Settings: settings})
			return err
		}
		clean, err := s.cleanSettings(*req.Settings)
		if err != nil {
			return err
		}
		cur, err := decodeSettings(ev.Settings)
		if err != nil {
			return err
		}
		if clean.JournalTimeZone == "" {
			clean.JournalTimeZone = cur.JournalTimeZone
		}
		clean.InviteCode = cur.InviteCode
		if clean.InviteOnly && clean.InviteCode == "" {
			clean.InviteCode = rand.Text()
		}
		if settings, err = json.Marshal(clean); err != nil {
			return err
		}
		journal, err := s.trackPoints(ctx, q, slug, u)
		if err != nil {
			return err
		}
		if _, err := q.UpdateEvent(ctx, db.UpdateEventParams{ID: ev.ID, Title: title, Settings: settings}); err != nil {
			return err
		}
		return journal("settings", "Судья изменяет настройки: очки пересчитаны")
	})
	if err != nil {
		return api.EventDetail{}, err
	}
	s.publishUpdate(eventID)
	return s.Get(ctx, slug, u)
}

// Join makes the user a participant of an active event. An invite-only
// event needs its invite code, except for people already in the event and
// admins.
func (s *Service) Join(ctx context.Context, u *auth.User, slug, invite string) (api.EventDetail, error) {
	if u == nil {
		return api.EventDetail{}, ErrUnauthenticated
	}
	err := s.inTx(ctx, func(q *db.Queries) error {
		ev, m, err := lockedMembership(ctx, q, slug, u)
		if err != nil {
			return err
		}
		if ev.Status != StatusActive {
			return fmt.Errorf("%w: ивент завершён", ErrConflict)
		}
		settings, err := decodeSettings(ev.Settings)
		if err != nil {
			return err
		}
		if settings.InviteOnly && m.EventID == 0 && !u.IsAdmin &&
			subtle.ConstantTimeCompare([]byte(invite), []byte(settings.InviteCode)) != 1 {
			return fmt.Errorf("%w: в этот ивент вступают по ссылке-приглашению", ErrForbidden)
		}
		_, err = q.UpsertMember(ctx, db.UpsertMemberParams{EventID: ev.ID, UserID: u.ID, IsParticipant: true})
		return err
	})
	if err != nil {
		return api.EventDetail{}, err
	}
	return s.Get(ctx, slug, u)
}

// NewInvite replaces the invite code, so an old link stops working. Judges only.
func (s *Service) NewInvite(ctx context.Context, u *auth.User, slug string) (api.EventDetail, error) {
	err := s.inTx(ctx, func(q *db.Queries) error {
		ev, err := judgeEvent(ctx, q, slug, u)
		if err != nil {
			return err
		}
		settings, err := decodeSettings(ev.Settings)
		if err != nil {
			return err
		}
		settings.InviteCode = rand.Text()
		raw, err := json.Marshal(settings)
		if err != nil {
			return err
		}
		_, err = q.UpdateEvent(ctx, db.UpdateEventParams{ID: ev.ID, Title: ev.Title, Settings: raw})
		return err
	})
	if err != nil {
		return api.EventDetail{}, err
	}
	return s.Get(ctx, slug, u)
}

// UpdateMember changes a member's roles. A member without roles stays in the
// event but neither plays nor judges. The last judge cannot lose the role.
// Judges only.
func (s *Service) UpdateMember(ctx context.Context, u *auth.User, slug string, userID int64, req api.UpdateMemberRequest) (api.EventDetail, error) {
	err := s.inTx(ctx, func(q *db.Queries) error {
		ev, err := judgeEvent(ctx, q, slug, u)
		if err != nil {
			return err
		}
		m, err := q.GetMember(ctx, db.GetMemberParams{EventID: ev.ID, UserID: userID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		participant, judge := m.IsParticipant, m.IsJudge
		if req.IsParticipant != nil {
			participant = *req.IsParticipant
		}
		if req.IsJudge != nil {
			judge = *req.IsJudge
		}
		if m.IsJudge && !judge {
			if err := lastJudgeCheck(ctx, q, ev.ID); err != nil {
				return err
			}
		}
		_, err = q.SetMemberRoles(ctx, db.SetMemberRolesParams{EventID: ev.ID, UserID: userID, IsParticipant: participant, IsJudge: judge})
		return err
	})
	if err != nil {
		return api.EventDetail{}, err
	}
	return s.Get(ctx, slug, u)
}

// RemoveMember removes a member from the event. Judges only.
func (s *Service) RemoveMember(ctx context.Context, u *auth.User, slug string, userID int64) (api.EventDetail, error) {
	err := s.inTx(ctx, func(q *db.Queries) error {
		ev, err := judgeEvent(ctx, q, slug, u)
		if err != nil {
			return err
		}
		m, err := q.GetMember(ctx, db.GetMemberParams{EventID: ev.ID, UserID: userID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if m.IsJudge {
			if err := lastJudgeCheck(ctx, q, ev.ID); err != nil {
				return err
			}
		}
		_, err = q.DeleteMember(ctx, db.DeleteMemberParams{EventID: ev.ID, UserID: userID})
		return err
	})
	if err != nil {
		return api.EventDetail{}, err
	}
	return s.Get(ctx, slug, u)
}

func lastJudgeCheck(ctx context.Context, q *db.Queries, eventID int64) error {
	n, err := q.CountJudges(ctx, eventID)
	if err != nil {
		return err
	}
	if n <= 1 {
		return fmt.Errorf("%w: в ивенте должен остаться хотя бы один судья", ErrConflict)
	}
	return nil
}

// Items lists the catalog with the event's weights and switches.
func (s *Service) Items(ctx context.Context, slug string) ([]api.ItemDef, error) {
	ev, _, err := s.event(ctx, slug, nil)
	if err != nil {
		return nil, err
	}
	settings, err := decodeSettings(ev.Settings)
	if err != nil {
		return nil, err
	}
	out := []api.ItemDef{}
	for _, d := range s.cat.All() {
		w := d.Weight
		if v, ok := settings.Weights[d.ID]; ok {
			w = v
		}
		item := api.ItemDef{
			ID: d.ID, Name: d.Name, Concept: d.Concept, Kind: string(d.Kind),
			DefaultWeight: d.Weight, Weight: w, Enabled: !slices.Contains(settings.Disabled, d.ID),
			Grantable:    game.GrantableBonus(d.ID) && w > 0 && !slices.Contains(settings.Disabled, d.ID),
			SpecialGames: []api.SpecialGame{},
		}
		for _, sg := range d.SpecialGames {
			item.SpecialGames = append(item.SpecialGames, api.SpecialGame{Key: sg.Key, Title: sg.Title})
		}
		item.Params = []api.ItemParam{}
		for _, p := range d.Params {
			v := p.Default
			if o, ok := settings.Params[d.ID][p.Name]; ok {
				v = o
			}
			item.Params = append(item.Params, api.ItemParam{Name: p.Name, Label: p.Label, Default: p.Default, Min: p.Min, Max: p.Max, Value: v})
		}
		out = append(out, item)
	}
	return out, nil
}

// --- settings -----------------------------------------------------------------

func decodeSettings(raw []byte) (api.EventSettings, error) {
	var st api.EventSettings
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &st); err != nil {
			return st, fmt.Errorf("events: bad settings: %w", err)
		}
	}
	if st.SpinsByHours == nil {
		st.SpinsByHours = []api.SpinsRow{}
	}
	if st.Weights == nil {
		st.Weights = map[string]int{}
	}
	if st.Disabled == nil {
		st.Disabled = []string{}
	}
	if st.Params == nil {
		st.Params = map[string]map[string]int{}
	}
	if st.Icons == nil {
		st.Icons = map[string]string{}
	}
	if st.JournalTimeZone == "" {
		st.JournalTimeZone = api.DefaultJournalTimeZone
	}
	return st, nil
}

// maxWheelSeconds caps how long a wheel may turn.
const maxWheelSeconds = 120

func (s *Service) cleanSettings(in api.EventSettings) (api.EventSettings, error) {
	out := api.EventSettings{
		StartSpins:   in.StartSpins,
		SpinsByHours: []api.SpinsRow{},
		Weights:      map[string]int{},
		Disabled:     []string{},
		Params:       map[string]map[string]int{},
		WebhookURL:   strings.TrimSpace(in.WebhookURL),

		GameWheelSeconds: in.GameWheelSeconds,
		ItemWheelSeconds: in.ItemWheelSeconds,
		RecordPoints:     in.RecordPoints,

		MaxGamesPerMember:      in.MaxGamesPerMember,
		JudgeGameSubmissions:   in.JudgeGameSubmissions,
		GameSubmissionDeadline: in.GameSubmissionDeadline,
		InviteOnly:             in.InviteOnly,
		Icons:                  map[string]string{},
	}
	out.JournalTimeZone = strings.TrimSpace(in.JournalTimeZone)
	if out.JournalTimeZone != "" {
		if _, err := JournalLocation(out.JournalTimeZone); err != nil {
			return out, err
		}
	}
	for id, link := range in.Icons {
		d := s.cat.Def(id)
		if d == nil {
			return out, invalid("неизвестный предмет %q", id)
		}
		clean, err := cleanImageURL(link, "иконка «"+d.Name+"»")
		if err != nil {
			return out, err
		}
		if clean != "" {
			out.Icons[id] = clean
		}
	}
	if out.GameSubmissionDeadline != "" {
		if _, err := time.Parse(time.DateOnly, out.GameSubmissionDeadline); err != nil {
			return out, invalid("срок приёма игр должен быть датой в формате ГГГГ-ММ-ДД")
		}
	}
	if out.MaxGamesPerMember < 0 || out.MaxGamesPerMember > 1000 {
		return out, invalid("лимит игр на участника: от 0 до 1000")
	}
	if p := out.RecordPoints; p != nil && (*p < 0 || *p > 100) {
		return out, invalid("очки за рекорд: от 0 до 100")
	}
	if out.StartSpins < 1 || out.StartSpins > 20 {
		return out, invalid("стартовых круток должно быть от 1 до 20")
	}
	for _, sec := range []int{out.GameWheelSeconds, out.ItemWheelSeconds} {
		if sec < 0 || sec > maxWheelSeconds {
			return out, invalid("колесо крутится от 1 до %d секунд (0 — как обычно)", maxWheelSeconds)
		}
	}
	if len(in.SpinsByHours) > 20 {
		return out, invalid("в таблице круток не больше 20 строк")
	}
	for i, r := range in.SpinsByHours {
		if r.MinHours < 0 || r.Spins < 0 || r.Spins > 20 {
			return out, invalid("таблица круток, строка %d: часы от 0, крутки от 0 до 20", i+1)
		}
		if i > 0 && r.MinHours <= in.SpinsByHours[i-1].MinHours {
			return out, invalid("таблица круток: часы должны возрастать")
		}
		out.SpinsByHours = append(out.SpinsByHours, r)
	}
	for id, w := range in.Weights {
		d := s.cat.Def(id)
		if d == nil {
			return out, invalid("неизвестный предмет %q", id)
		}
		if w < 0 || w > 1000 {
			return out, invalid("вес «%s»: от 0 до 1000", d.Name)
		}
		if w != d.Weight {
			out.Weights[id] = w // store only real overrides
		}
	}
	for _, id := range in.Disabled {
		if s.cat.Def(id) == nil {
			return out, invalid("неизвестный предмет %q", id)
		}
		if !slices.Contains(out.Disabled, id) {
			out.Disabled = append(out.Disabled, id)
		}
	}
	slices.Sort(out.Disabled)
	for id, params := range in.Params {
		d := s.cat.Def(id)
		if d == nil {
			return out, invalid("неизвестный предмет %q", id)
		}
		for name, v := range params {
			p := findParam(d, name)
			if p == nil {
				return out, invalid("у «%s» нет параметра %q", d.Name, name)
			}
			if v < p.Min || v > p.Max {
				return out, invalid("«%s», %s: от %d до %d", d.Name, p.Label, p.Min, p.Max)
			}
			if v != p.Default { // store only real overrides
				if out.Params[id] == nil {
					out.Params[id] = map[string]int{}
				}
				out.Params[id][name] = v
			}
		}
	}
	if out.WebhookURL != "" && !notify.AllowedWebhook(out.WebhookURL) {
		return out, invalid("вебхук должен быть адресом вебхука Discord: https://discord.com/api/webhooks/…")
	}
	return out, nil
}

func findParam(d *game.Def, name string) *game.Param {
	for i := range d.Params {
		if d.Params[i].Name == name {
			return &d.Params[i]
		}
	}
	return nil
}

// --- helpers ------------------------------------------------------------------

func cleanTitle(s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > max {
		return "", invalid("название: от 1 до %d символов", max)
	}
	return s, nil
}

func (s *Service) inTx(ctx context.Context, fn func(q *db.Queries) error) error {
	tx, err := s.st.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	if err := fn(s.st.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
