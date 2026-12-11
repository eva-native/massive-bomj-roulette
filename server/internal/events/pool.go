package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	_ "time/tzdata" // the production image need not provide zoneinfo
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/eva-native/massive-bomj-roulette/server/internal/api"
	"github.com/eva-native/massive-bomj-roulette/server/internal/auth"
	"github.com/eva-native/massive-bomj-roulette/server/internal/game"
	"github.com/eva-native/massive-bomj-roulette/server/internal/store/db"
)

const (
	minYear = 1950
	maxYear = 2100
)

func poolWriteSettings(ev db.Event, m db.EventMember) (api.EventSettings, error) {
	if ev.Status != StatusActive {
		return api.EventSettings{}, ErrConflict
	}
	if !m.IsParticipant && !m.IsJudge {
		return api.EventSettings{}, fmt.Errorf("%w: сначала присоединитесь к ивенту", ErrForbidden)
	}
	settings, err := decodeSettings(ev.Settings)
	if err != nil {
		return api.EventSettings{}, err
	}
	if settings.JudgeGameSubmissions && !m.IsJudge {
		return api.EventSettings{}, ErrForbidden
	}
	return settings, nil
}

// canEdit: the author of a record or a judge.
func canEdit(u *auth.User, m db.EventMember, addedBy int64) error {
	if m.IsJudge || u.ID == addedBy {
		return nil
	}
	return fmt.Errorf("%w: менять запись может её автор или судья", ErrForbidden)
}

// --- games --------------------------------------------------------------------

func toGame(g db.Game, addedByName string) api.Game {
	out := api.Game{
		ID: g.ID, Title: g.Title, HLTBHours: int(g.HltbHours), Rating: int(g.Rating), Year: int(g.Year),
		AddedBy: g.AddedBy, AddedByName: addedByName, CoverURL: g.CoverUrl, Description: g.Description,
	}
	if g.SpecialKey != nil {
		out.SpecialKey = *g.SpecialKey
	}
	out.BasePoints = game.BasePoints(game.Game{HLTB: out.HLTBHours, Rating: out.Rating, Year: out.Year})
	return out
}

func (s *Service) Games(ctx context.Context, slug string) ([]api.Game, error) {
	return s.listGames(ctx, slug, nil, false)
}

func (s *Service) PrivateGames(ctx context.Context, slug string, viewer *auth.User) ([]api.Game, error) {
	return s.listGames(ctx, slug, viewer, true)
}

func (s *Service) listGames(ctx context.Context, slug string, viewer *auth.User, private bool) ([]api.Game, error) {
	ev, member, err := s.event(ctx, slug, viewer)
	if err != nil {
		return nil, err
	}
	if private && !member.IsJudge {
		return nil, ErrForbidden
	}
	rows, err := s.st.ListGames(ctx, ev.ID)
	if err != nil {
		return nil, err
	}
	out := make([]api.Game, 0, len(rows))
	for _, r := range rows {
		if (r.SpecialKey != nil) != private {
			continue
		}
		out = append(out, toGame(db.Game{
			ID: r.ID, EventID: r.EventID, AddedBy: r.AddedBy, Title: r.Title, HltbHours: r.HltbHours,
			Rating: r.Rating, Year: r.Year, SpecialKey: r.SpecialKey, CoverUrl: r.CoverUrl, Description: r.Description,
		}, r.AddedByName))
	}
	return out, nil
}

type cleanGame struct {
	title              string
	hltb, rating, year int32
	specialKey         *string
	cover              string
}

// maxCoverLen caps the length of a cover link.
const maxCoverLen = 500

func (s *Service) cleanGame(in api.GameInput, m db.EventMember, keep *string) (cleanGame, error) {
	title, err := cleanTitle(in.Title, maxGameTitleLen)
	if err != nil {
		return cleanGame{}, err
	}
	switch {
	case in.HLTBHours < 0 || in.HLTBHours > 999:
		return cleanGame{}, invalid("часы HLTB: от 0 до 999")
	case in.Rating < 0 || in.Rating > 100:
		return cleanGame{}, invalid("рейтинг: от 0 до 100")
	case in.Year < minYear || in.Year > maxYear:
		return cleanGame{}, invalid("год: от %d до %d", minYear, maxYear)
	}
	out := cleanGame{title: title, hltb: int32(in.HLTBHours), rating: int32(in.Rating), year: int32(in.Year), specialKey: keep}
	if out.cover, err = cleanImageURL(in.CoverURL, "обложка"); err != nil {
		return cleanGame{}, err
	}

	key := strings.TrimSpace(in.SpecialKey)
	current := ""
	if keep != nil {
		current = *keep
	}
	if key != current {
		if !m.IsJudge {
			return cleanGame{}, fmt.Errorf("%w: особые игры отмечает судья", ErrForbidden)
		}
		if key != "" && !s.knownSpecialKey(key) {
			return cleanGame{}, invalid("неизвестная особая игра %q", key)
		}
		out.specialKey = nil
		if key != "" {
			out.specialKey = &key
		}
	}
	return out, nil
}

var Moscow = func() *time.Location {
	loc, err := time.LoadLocation(api.DefaultJournalTimeZone)
	if err != nil {
		panic(err)
	}
	return loc
}()

func submissionsClosed(deadline string, now time.Time) bool {
	return deadline != "" && now.In(Moscow).Format(time.DateOnly) > deadline
}

// cleanImageURL checks an optional https link to a picture.
func cleanImageURL(raw, what string) (string, error) {
	u := strings.TrimSpace(raw)
	switch {
	case u == "":
		return "", nil
	case !strings.HasPrefix(u, "https://"):
		return "", invalid("%s — ссылка https://", what)
	case len(u) > maxCoverLen:
		return "", invalid("%s: ссылка не длиннее %d символов", what, maxCoverLen)
	}
	return u, nil
}

func (s *Service) knownSpecialKey(key string) bool {
	for _, d := range s.cat.All() {
		for _, sg := range d.SpecialGames {
			if sg.Key == key {
				return true
			}
		}
	}
	return false
}

func (s *Service) writePool(ctx context.Context, u *auth.User, slug string, write func(*db.Queries, db.Event, db.EventMember, api.EventSettings) error) error {
	if u == nil {
		return ErrUnauthenticated
	}
	var eventID int64
	err := s.inTx(ctx, func(q *db.Queries) error {
		// Serialize submissions with changes to event settings and other submissions.
		ev, err := q.GetEventForGameSubmission(ctx, slug)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		eventID = ev.ID
		if ev.Status != StatusActive {
			return ErrConflict
		}
		m, err := q.GetMember(ctx, db.GetMemberParams{EventID: ev.ID, UserID: u.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrForbidden
		}
		if err != nil {
			return err
		}
		settings, err := poolWriteSettings(ev, m)
		if err != nil {
			return err
		}
		return write(q, ev, m, settings)
	})
	if err == nil {
		s.publishUpdate(eventID)
	}
	return err
}

func (s *Service) writeGame(ctx context.Context, u *auth.User, slug string, write func(*db.Queries, db.Event, db.EventMember, api.EventSettings) (db.Game, error)) (api.Game, error) {
	var result api.Game
	err := s.writePool(ctx, u, slug, func(q *db.Queries, ev db.Event, m db.EventMember, settings api.EventSettings) error {
		if !m.IsJudge && submissionsClosed(settings.GameSubmissionDeadline, time.Now()) {
			return fmt.Errorf("%w: срок приёма игр истёк", ErrConflict)
		}
		row, err := write(q, ev, m, settings)
		if err != nil {
			return err
		}
		author, err := q.GetUser(ctx, row.AddedBy)
		if err != nil {
			return err
		}
		result = toGame(row, author.Name)
		return nil
	})
	return result, err
}

func (s *Service) AddGame(ctx context.Context, u *auth.User, slug string, in api.GameInput) (api.Game, error) {
	return s.writeGame(ctx, u, slug, func(q *db.Queries, ev db.Event, m db.EventMember, settings api.EventSettings) (db.Game, error) {
		if !m.IsJudge && in.SubmittedBy != 0 {
			return db.Game{}, ErrForbidden
		}
		g, err := s.cleanGame(in, m, nil)
		if err != nil {
			return db.Game{}, err
		}
		owner := u.ID
		limited := !m.IsJudge
		if settings.JudgeGameSubmissions && g.specialKey == nil {
			if in.SubmittedBy == 0 {
				return db.Game{}, invalid("выберите участника, предложившего игру")
			}
			target, err := q.GetMember(ctx, db.GetMemberParams{EventID: ev.ID, UserID: in.SubmittedBy})
			if errors.Is(err, pgx.ErrNoRows) {
				return db.Game{}, invalid("выберите участника этого ивента")
			}
			if err != nil {
				return db.Game{}, err
			}
			if !target.IsParticipant {
				return db.Game{}, invalid("выберите участника этого ивента")
			}
			owner, limited = target.UserID, true
		} else if in.SubmittedBy != 0 {
			return db.Game{}, invalid("выбор участника доступен для обычной игры в судейском режиме")
		}
		if limited && settings.MaxGamesPerMember > 0 {
			n, err := q.CountGamesAddedBy(ctx, db.CountGamesAddedByParams{EventID: ev.ID, AddedBy: owner})
			if err != nil {
				return db.Game{}, err
			}
			if n >= int64(settings.MaxGamesPerMember) {
				return db.Game{}, fmt.Errorf("%w: можно добавить не больше %d игр на участника", ErrConflict, settings.MaxGamesPerMember)
			}
		}
		description, err := cleanDescription(in.Description, nil)
		if err != nil {
			return db.Game{}, err
		}
		return q.CreateGame(ctx, db.CreateGameParams{EventID: ev.ID, AddedBy: owner, Title: g.title, HltbHours: g.hltb, Rating: g.rating, Year: g.year, SpecialKey: g.specialKey, CoverUrl: g.cover, Description: description})
	})
}

func (s *Service) UpdateGame(ctx context.Context, u *auth.User, slug string, id int64, in api.GameInput) (api.Game, error) {
	return s.writeGame(ctx, u, slug, func(q *db.Queries, ev db.Event, m db.EventMember, _ api.EventSettings) (db.Game, error) {
		cur, err := q.GetGame(ctx, db.GetGameParams{ID: id, EventID: ev.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return db.Game{}, ErrNotFound
		}
		if err != nil {
			return db.Game{}, err
		}
		if cur.SpecialKey != nil && !m.IsJudge {
			return db.Game{}, ErrNotFound
		}
		if err := canEdit(u, m, cur.AddedBy); err != nil {
			return db.Game{}, err
		}
		g, err := s.cleanGame(in, m, cur.SpecialKey)
		if err != nil {
			return db.Game{}, err
		}
		if !samePool(cur.SpecialKey, g.specialKey) {
			return db.Game{}, invalid("пул игры задаётся при добавлении")
		}
		description, err := cleanDescription(in.Description, cur.Description)
		if err != nil {
			return db.Game{}, err
		}
		journal := func(string, string) error { return nil }
		if g.hltb != cur.HltbHours || g.rating != cur.Rating || g.year != cur.Year {
			journal, err = s.trackPoints(ctx, q, slug, u)
			if err != nil {
				return db.Game{}, err
			}
		}
		row, err := q.UpdateGame(ctx, db.UpdateGameParams{
			ID: id, EventID: ev.ID, Title: g.title, HltbHours: g.hltb, Rating: g.rating, Year: g.year, SpecialKey: g.specialKey,
			CoverUrl: g.cover, Description: description,
		})
		if err != nil {
			return db.Game{}, err
		}
		return row, journal("edit_game", fmt.Sprintf("Изменены данные игры «%s»: очки пересчитаны", row.Title))
	})
}

func samePool(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (s *Service) DeleteGame(ctx context.Context, u *auth.User, slug string, id int64) error {
	return s.writePool(ctx, u, slug, func(q *db.Queries, ev db.Event, m db.EventMember, _ api.EventSettings) error {
		cur, err := q.GetGame(ctx, db.GetGameParams{ID: id, EventID: ev.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if cur.SpecialKey != nil && !m.IsJudge {
			return ErrNotFound
		}
		if err := canEdit(u, m, cur.AddedBy); err != nil {
			return err
		}
		if s.usage != nil {
			used, err := s.usage.GameInUse(ctx, q, slug, id)
			if err != nil {
				return err
			}
			if used {
				return fmt.Errorf("%w: игра уже выпадала на колесе или доступна для выбора; её можно только исправить", ErrConflict)
			}
		}
		_, err = q.DeleteGame(ctx, db.DeleteGameParams{ID: id, EventID: ev.ID})
		return err
	})
}

func cleanDescription(raw json.RawMessage, current *string) (*string, error) {
	if raw == nil {
		return current, nil
	}
	var value *string
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, invalid("описание должно быть текстом")
	}
	if value == nil {
		return nil, nil
	}
	text := strings.TrimSpace(*value)
	if strings.ContainsRune(text, 0) {
		return nil, invalid("описание не должно содержать нулевой символ")
	}
	if utf8.RuneCountInString(text) > 1000 {
		return nil, invalid("описание — не больше 1000 символов")
	}
	if text == "" {
		return nil, nil
	}
	return &text, nil
}

// --- movies -------------------------------------------------------------------

func MovieView(id int64, title string, addedBy int64, name string, year, ratingTenths *int32, posterURL string) api.Movie {
	out := api.Movie{ID: id, Title: title, AddedBy: addedBy, AddedByName: name, Year: year, PosterURL: posterURL}
	if ratingTenths != nil {
		rating := float64(*ratingTenths) / 10
		out.Rating = &rating
	}
	return out
}

func movieMetadata(in api.MovieInput, current db.Movie) (year, rating *int32, err error) {
	year, rating = current.Year, current.RatingTenths
	if in.Year != nil {
		if err := json.Unmarshal(in.Year, &year); err != nil || (year != nil && (*year < 1888 || *year > 2100)) {
			return nil, nil, invalid("год фильма — целое число от 1888 до 2100")
		}
	}
	if in.Rating != nil {
		var number *float64
		if err := json.Unmarshal(in.Rating, &number); err != nil {
			return nil, nil, invalid("оценка фильма — от 1 до 10 с точностью до десятых")
		}
		rating = nil
		if number != nil {
			tenths := math.Round(*number * 10)
			if *number < 1 || *number > 10 || float64(tenths)/10 != *number {
				return nil, nil, invalid("оценка фильма — от 1 до 10 с точностью до десятых")
			}
			value := int32(tenths)
			rating = &value
		}
	}
	return year, rating, nil
}

func (s *Service) Movies(ctx context.Context, slug string) ([]api.Movie, error) {
	ev, _, err := s.event(ctx, slug, nil)
	if err != nil {
		return nil, err
	}
	rows, err := s.st.ListMovies(ctx, ev.ID)
	if err != nil {
		return nil, err
	}
	out := make([]api.Movie, 0, len(rows))
	for _, r := range rows {
		out = append(out, MovieView(r.ID, r.Title, r.AddedBy, r.AddedByName, r.Year, r.RatingTenths, r.PosterUrl))
	}
	return out, nil
}

func (s *Service) AddMovie(ctx context.Context, u *auth.User, slug string, in api.MovieInput) (api.Movie, error) {
	var result api.Movie
	err := s.writePool(ctx, u, slug, func(q *db.Queries, ev db.Event, _ db.EventMember, _ api.EventSettings) error {
		title, err := cleanTitle(in.Title, maxGameTitleLen)
		if err != nil {
			return err
		}
		year, rating, err := movieMetadata(in, db.Movie{})
		if err != nil {
			return err
		}
		poster := ""
		if in.PosterURL != nil {
			poster, err = cleanImageURL(*in.PosterURL, "постер")
			if err != nil {
				return err
			}
		}
		row, err := q.CreateMovie(ctx, db.CreateMovieParams{EventID: ev.ID, AddedBy: u.ID, Title: title, Year: year, RatingTenths: rating, PosterUrl: poster})
		if err != nil {
			return err
		}
		result = MovieView(row.ID, row.Title, row.AddedBy, u.Name, row.Year, row.RatingTenths, row.PosterUrl)
		return nil
	})
	return result, err
}

func (s *Service) UpdateMovie(ctx context.Context, u *auth.User, slug string, id int64, in api.MovieInput) (api.Movie, error) {
	var result api.Movie
	err := s.writePool(ctx, u, slug, func(q *db.Queries, ev db.Event, m db.EventMember, _ api.EventSettings) error {
		cur, err := q.GetMovie(ctx, db.GetMovieParams{ID: id, EventID: ev.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := canEdit(u, m, cur.AddedBy); err != nil {
			return err
		}
		title, err := cleanTitle(in.Title, maxGameTitleLen)
		if err != nil {
			return err
		}
		year, rating, err := movieMetadata(in, cur)
		if err != nil {
			return err
		}
		poster := cur.PosterUrl
		if in.PosterURL != nil {
			poster, err = cleanImageURL(*in.PosterURL, "постер")
			if err != nil {
				return err
			}
		}
		row, err := q.UpdateMovie(ctx, db.UpdateMovieParams{ID: id, EventID: ev.ID, Title: title, Year: year, RatingTenths: rating, PosterUrl: poster})
		if err != nil {
			return err
		}
		author, err := q.GetUser(ctx, row.AddedBy)
		if err != nil {
			return err
		}
		result = MovieView(row.ID, row.Title, row.AddedBy, author.Name, row.Year, row.RatingTenths, row.PosterUrl)
		return nil
	})
	return result, err
}

func (s *Service) DeleteMovie(ctx context.Context, u *auth.User, slug string, id int64) error {
	return s.writePool(ctx, u, slug, func(q *db.Queries, ev db.Event, m db.EventMember, _ api.EventSettings) error {
		cur, err := q.GetMovie(ctx, db.GetMovieParams{ID: id, EventID: ev.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := canEdit(u, m, cur.AddedBy); err != nil {
			return err
		}
		_, err = q.DeleteMovie(ctx, db.DeleteMovieParams{ID: id, EventID: ev.ID})
		return err
	})
}
