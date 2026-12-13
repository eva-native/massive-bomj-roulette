package play

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/eva-native/massive-bomj-roulette/server/internal/api"
	"github.com/eva-native/massive-bomj-roulette/server/internal/events"
)

func TestBabinaReviewIsPublishedOnlyAfterConfirmation(t *testing.T) {
	f := newFixture(t)
	ev, err := f.events.Get(f.ctx, "lbr", f.admin)
	if err != nil {
		t.Fatal(err)
	}
	settings := ev.Settings
	settings.Disabled = slices.DeleteFunc(settings.Disabled, func(id string) bool { return id == "babina" })
	if _, err := f.events.Update(f.ctx, f.admin, "lbr", api.UpdateEventRequest{Settings: &settings}); err != nil {
		t.Fatal(err)
	}
	f.addGame(f.alice, "G", 10, 80, 2015)
	if _, err := f.events.AddMovie(f.ctx, f.bob, "lbr", api.MovieInput{
		Title: "Шрек", Year: json.RawMessage("2001"), Rating: json.RawMessage("8.2"),
	}); err != nil {
		t.Fatal(err)
	}
	f.spin(f.alice, "babina")
	f.spin(f.alice, "ne_shturm")
	f.spin(f.alice, "ne_shturm")
	f.spin(f.alice, "G")
	turn := f.spin(f.alice, "Шрек").View.Turn
	step := turn.Current
	if step.Kind != "watch_movie" || step.Movie == nil || *step.Movie.Year != 2001 || *step.Movie.Rating != 8.2 {
		t.Fatalf("watch step = %+v", step)
	}
	if timer, err := f.play.PlayTime(f.ctx, "lbr", f.alice, f.alice.ID); err != nil || timer.CanEdit {
		t.Fatalf("game timer available during the movie: %+v, %v", timer, err)
	}
	req := api.WatchMovieRequest{Rating: 9, Review: "Хороший фильм"}
	view, err := f.play.WatchMovie(f.ctx, "lbr", f.alice, step.ID, req)
	if err != nil || view.Turn.Current.Kind != "play" || view.Points != 0 {
		t.Fatalf("watch submission = %+v, %v", view, err)
	}
	if _, err := f.play.WatchMovie(f.ctx, "lbr", f.alice, step.ID, req); !errors.Is(err, events.ErrConflict) {
		t.Fatalf("duplicate watch = %v", err)
	}
	seePublic := func() []api.MovieReview {
		t.Helper()
		view, err := f.play.Player(f.ctx, "lbr", nil, f.alice.ID)
		if err != nil {
			t.Fatal(err)
		}
		return view.Turn.Playthrough.MovieReviews
	}
	if got := seePublic(); len(got) != 0 {
		t.Fatalf("unconfirmed movie review is public: %+v", got)
	}
	q, err := f.play.Queue(f.ctx, "lbr", f.admin)
	if err != nil || len(q) != 1 || q[0].Item.MovieReview == nil || q[0].Item.MovieReview.Review != req.Review {
		t.Fatalf("judge queue = %+v, %v", q, err)
	}
	if err := f.play.ConfirmItem(f.ctx, "lbr", f.admin, q[0].ID, false, "Дополните отзыв"); err != nil {
		t.Fatal(err)
	}
	req.Review = "Исправленный отзыв"
	if _, err := f.play.WatchMovie(f.ctx, "lbr", f.alice, step.ID, req); err != nil {
		t.Fatal(err)
	}
	if err := f.play.ConfirmItem(f.ctx, "lbr", f.admin, q[0].ID, true, ""); err != nil {
		t.Fatal(err)
	}
	if got := seePublic(); len(got) != 1 || got[0].Rating != 9 || got[0].Review != req.Review {
		t.Fatalf("published movie reviews: %+v", got)
	}
}

func TestBabinaReviewStaysWithTheGameThatTechnicallyDropped(t *testing.T) {
	f := newFixture(t)
	ev, err := f.events.Get(f.ctx, "lbr", f.admin)
	if err != nil {
		t.Fatal(err)
	}
	settings := ev.Settings
	settings.Disabled = slices.DeleteFunc(settings.Disabled, func(id string) bool { return id == "babina" })
	if _, err := f.events.Update(f.ctx, f.admin, "lbr", api.UpdateEventRequest{Settings: &settings}); err != nil {
		t.Fatal(err)
	}
	f.addGame(f.alice, "Исходная игра", 10, 80, 2015)
	f.addGame(f.bob, "Следующая игра", 10, 80, 2015)
	if _, err := f.events.AddMovie(f.ctx, f.bob, "lbr", api.MovieInput{Title: "Шрек"}); err != nil {
		t.Fatal(err)
	}
	f.spin(f.alice, "babina")
	f.spin(f.alice, "ne_shturm")
	f.spin(f.alice, "ne_shturm")
	f.spin(f.alice, "Исходная игра")
	turn := f.spin(f.alice, "Шрек").View.Turn
	req := api.WatchMovieRequest{Rating: 9, Review: "Хороший фильм"}
	view, err := f.play.WatchMovie(f.ctx, "lbr", f.alice, turn.Current.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	originalID, itemID := view.Turn.Playthrough.ID, view.Turn.Items[0].ID

	publicView := func() api.PlayerView {
		t.Helper()
		view, err := f.play.Player(f.ctx, "lbr", nil, f.alice.ID)
		if err != nil {
			t.Fatal(err)
		}
		return view
	}
	checkOriginal := func(view api.PlayerView, published bool) {
		t.Helper()
		for _, pt := range view.History {
			if pt.ID != originalID {
				continue
			}
			if !published && len(pt.MovieReviews) != 0 {
				t.Fatalf("unconfirmed movie review leaked: %+v", pt.MovieReviews)
			}
			if published && (len(pt.MovieReviews) != 1 || pt.MovieReviews[0].Rating != req.Rating || pt.MovieReviews[0].Review != req.Review) {
				t.Fatalf("published reviews on original game: %+v", pt.MovieReviews)
			}
			return
		}
		t.Fatal("technically dropped game is missing from history")
	}

	if _, err := f.play.Finish(f.ctx, "lbr", f.alice, view.Turn.Current.ID, api.FinishRequest{Outcome: "tech"}); err != nil {
		t.Fatal(err)
	}
	if err := f.play.ConfirmGame(f.ctx, "lbr", f.admin, originalID, true, ""); err != nil {
		t.Fatal(err)
	}
	checkOriginal(publicView(), false)
	queue, err := f.play.Queue(f.ctx, "lbr", f.admin)
	if err != nil || len(queue) != 1 || queue[0].ID != itemID || queue[0].Game != "Исходная игра" ||
		queue[0].Item.MovieReview == nil || queue[0].Item.MovieReview.Review != req.Review {
		t.Fatalf("review in the judge's queue after the drop: %+v, %v", queue, err)
	}
	if err := f.play.ConfirmItem(f.ctx, "lbr", f.admin, itemID, true, ""); err != nil {
		t.Fatal(err)
	}
	checkOriginal(publicView(), true)

	f.spin(f.alice, "Следующая игра")
	public := publicView()
	checkOriginal(public, true)
	if len(public.Turn.Playthrough.MovieReviews) != 0 {
		t.Fatalf("review moved to next game: %+v", public.Turn.Playthrough.MovieReviews)
	}
	i := slices.IndexFunc(public.Turn.Items, func(item api.ItemView) bool { return item.ID == itemID })
	if i < 0 || public.Turn.Items[i].MovieReview != nil {
		t.Fatalf("carried item must not show the old review: %+v", public.Turn.Items)
	}
}

func TestEditOwnReview(t *testing.T) {
	f := newFixture(t)
	f.addGame(f.alice, "G", 10, 80, 2015)
	for i := 0; i < 3; i++ {
		f.spin(f.alice, "opaaa")
	}
	f.spin(f.alice, "G")
	id := f.view(f.alice).Turn.Playthrough.ID
	if err := f.play.EditReview(f.ctx, "lbr", f.alice, id, api.EditReviewRequest{Review: "Рано"}); !errors.Is(err, events.ErrConflict) {
		t.Fatalf("editing unfinished game: %v", err)
	}
	if _, err := f.play.Finish(f.ctx, "lbr", f.alice, f.view(f.alice).Turn.Current.ID, api.FinishRequest{Outcome: "completed", Hours: 8, Review: "Обзор", Rating: new(8)}); err != nil {
		t.Fatal(err)
	}
	if err := f.play.EditReview(f.ctx, "lbr", f.alice, id, api.EditReviewRequest{Review: "До подтверждения"}); err != nil {
		t.Fatal(err)
	}
	if err := f.play.ConfirmGame(f.ctx, "lbr", f.admin, id, true, ""); err != nil {
		t.Fatal(err)
	}
	before := f.view(f.alice)
	ss, err := f.play.read(f.ctx, "lbr", f.alice)
	if err != nil {
		t.Fatal(err)
	}
	stream, unsubscribe := f.broker.Subscribe(ss.ev.ID)
	defer unsubscribe()
	if err := f.play.EditReview(f.ctx, "lbr", f.alice, id, api.EditReviewRequest{Review: "  После подтверждения  "}); err != nil {
		t.Fatal(err)
	}
	after := f.view(f.alice)
	if after.History[0].Review != "После подтверждения" {
		t.Fatalf("review = %q", after.History[0].Review)
	}
	after.History[0].Review = before.History[0].Review
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("review edit changed scoring, confirmation or turn: before=%+v after=%+v", before, after)
	}
	select {
	case msg := <-stream:
		if msg.Kind != "review" {
			t.Fatalf("SSE kind = %q", msg.Kind)
		}
	default:
		t.Fatal("review edit did not publish an update")
	}
	acts, err := f.play.Activity(f.ctx, "lbr", 1)
	if err != nil || len(acts) != 1 || acts[0].Kind != "review" {
		t.Fatalf("review activity: %v %v", acts, err)
	}
	for _, tc := range []struct {
		name   string
		review string
	}{
		{"empty", "  "},
		{"too long", strings.Repeat("я", api.MaxReview+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var invalid *events.InvalidError
			if err := f.play.EditReview(f.ctx, "lbr", f.alice, id, api.EditReviewRequest{Review: tc.review}); !errors.As(err, &invalid) {
				t.Fatalf("invalid review: %v", err)
			}
		})
	}
	if err := f.play.EditReview(f.ctx, "lbr", f.bob, id, api.EditReviewRequest{Review: "Чужой"}); !errors.Is(err, events.ErrForbidden) {
		t.Fatalf("editing another player's review: %v", err)
	}
	if err := f.play.EditReview(f.ctx, "lbr", nil, id, api.EditReviewRequest{Review: "Без входа"}); !errors.Is(err, events.ErrUnauthenticated) {
		t.Fatalf("anonymous edit: %v", err)
	}
	if err := f.play.EditReview(f.ctx, "lbr", f.alice, -1, api.EditReviewRequest{Review: "Нет игры"}); !errors.Is(err, events.ErrNotFound) {
		t.Fatalf("missing game: %v", err)
	}
	if err := f.play.FinishEvent(f.ctx, "lbr", f.admin); err != nil {
		t.Fatal(err)
	}
	if err := f.play.EditReview(f.ctx, "lbr", f.alice, id, api.EditReviewRequest{Review: "Поздно"}); !errors.Is(err, events.ErrConflict) {
		t.Fatalf("editing frozen event: %v", err)
	}
}

func TestJournalistMinimumReview(t *testing.T) {
	f := newFixture(t)
	d, err := f.events.Get(f.ctx, "lbr", f.admin)
	if err != nil {
		t.Fatal(err)
	}
	settings := d.Settings
	settings.Disabled = slices.DeleteFunc(settings.Disabled, func(id string) bool { return id == "game_journalist" })
	if _, err := f.events.Update(f.ctx, f.admin, "lbr", api.UpdateEventRequest{Settings: &settings}); err != nil {
		t.Fatal(err)
	}
	f.addGame(f.alice, "A", 10, 80, 2015)
	f.addGame(f.bob, "B", 10, 80, 2015)
	for range 3 {
		f.spin(f.alice, "ne_shturm")
	}
	first := f.spin(f.alice, "A").View.Turn
	if _, err := f.play.Finish(f.ctx, "lbr", f.alice, first.Current.ID, api.FinishRequest{Outcome: "dropped", Hours: 1, Review: "Кратко", Rating: new(5)}); err != nil {
		t.Fatal(err)
	}
	if err := f.play.ConfirmGame(f.ctx, "lbr", f.admin, first.Playthrough.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	f.spin(f.alice, "game_journalist")
	turn := f.spin(f.alice, "B").View.Turn
	short := strings.Repeat("слово ", 299)
	req := api.FinishRequest{Outcome: "completed", Hours: 8, Review: short, Rating: new(8)}
	var invalid *events.InvalidError
	if _, err := f.play.Finish(f.ctx, "lbr", f.alice, turn.Current.ID, req); !errors.As(err, &invalid) {
		t.Fatalf("299 words: %v", err)
	}
	req.Review += "итог"
	if _, err := f.play.Finish(f.ctx, "lbr", f.alice, turn.Current.ID, req); err != nil {
		t.Fatal(err)
	}
	if err := f.play.EditReview(f.ctx, "lbr", f.alice, turn.Playthrough.ID, api.EditReviewRequest{Review: short}); !errors.As(err, &invalid) {
		t.Fatalf("short edit: %v", err)
	}
}
