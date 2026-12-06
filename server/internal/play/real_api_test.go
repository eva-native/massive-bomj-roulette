package play

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eva-native/massive-bomj-roulette/server/internal/api"
	"github.com/eva-native/massive-bomj-roulette/server/internal/auth"
	"github.com/eva-native/massive-bomj-roulette/server/internal/events"
)

func TestReportPreviewAdjustmentAndArchive(t *testing.T) {
	f := newFixture(t)
	f.addGame(f.alice, "Portal", 10, 90, 2024)
	for range 3 {
		f.spin(f.alice, "opaaa")
	}
	turn := f.spin(f.alice, "Portal").View.Turn
	stepID, reportID := turn.Current.ID, turn.Playthrough.ID
	const historicalProof = "https://example.test/historical"
	if err := f.play.write(f.ctx, "lbr", f.admin, func(ss *session) error {
		ss.st.Playthrough(reportID).Proof = historicalProof
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	finish := func(rating int, hours float64) {
		t.Helper()
		if _, err := f.play.Finish(f.ctx, "lbr", f.alice, stepID, api.FinishRequest{
			Outcome: "completed", Hours: hours, Review: "Обзор", Rating: &rating,
		}); err != nil {
			t.Fatal(err)
		}
	}
	getPending := func() api.QueueEntry {
		t.Helper()
		queue, err := f.play.Queue(f.ctx, "lbr", f.admin)
		if err != nil || len(queue) != 1 || queue[0].Revision == nil || queue[0].ScorePreview == nil {
			t.Fatalf("queue = %+v, %v", queue, err)
		}
		return queue[0]
	}
	finish(7, 8)
	first := getPending()
	if *first.Playthrough.Rating != 7 || len(first.Playthrough.Effects) != 3 || first.ScorePreview.PlaythroughPoints != 31 {
		t.Fatalf("first report = %+v, preview = %+v", first.Playthrough, first.ScorePreview)
	}
	board, err := f.play.Leaderboard(f.ctx, "lbr", nil)
	if err != nil || board[0].RatingCount != 0 || board[0].AverageRating != nil {
		t.Fatalf("pending report counted: %+v, %v", board, err)
	}
	if err := f.play.ConfirmGame(f.ctx, "lbr", f.admin, reportID, false, "Повторите"); err != nil {
		t.Fatal(err)
	}
	finish(10, 9)
	second := getPending()
	zero := 0
	req := api.ConfirmPlaythroughRequest{Accept: true, Revision: first.Revision, PointsOverride: &zero, Reason: "Решение"}
	if err := f.play.ConfirmPlaythrough(f.ctx, "lbr", f.admin, reportID, req); !errors.Is(err, events.ErrConflict) {
		t.Fatalf("old revision = %v", err)
	}
	req.Revision = second.Revision
	if err := f.play.ConfirmPlaythrough(f.ctx, "lbr", f.admin, reportID, req); err != nil {
		t.Fatal(err)
	}
	if err := f.play.ConfirmPlaythrough(f.ctx, "lbr", f.admin, reportID, req); !errors.Is(err, events.ErrConflict) {
		t.Fatalf("duplicate confirm = %v", err)
	}
	v := f.view(f.alice)
	if len(v.History) != 1 || v.History[0].Points != 0 || *v.History[0].Rating != 10 ||
		v.Entries[len(v.Entries)-1].Label != "Судейская поправка" {
		t.Fatalf("confirmed report = %+v, entries = %+v", v.History, v.Entries)
	}
	activity, err := f.play.Activity(f.ctx, "lbr", 1)
	if err != nil || len(activity) != 1 || activity[0].Kind != "confirm" ||
		*activity[0].TargetUserID != f.alice.ID || *activity[0].ActorUserID != f.admin.ID ||
		*activity[0].PointsDelta != 0 || *activity[0].Outcome != "completed" {
		t.Fatalf("activity = %+v, %v", activity, err)
	}
	if err := f.play.EditPlaythrough(f.ctx, "lbr", f.admin, reportID, api.EditPlaythroughRequest{Hours: 8, Review: "Уточнение"}); err != nil {
		t.Fatal(err)
	}
	if got := f.view(f.alice).History[0].Points; got != 1 {
		t.Fatalf("saved adjustment after recalculation = %d points, want 1", got)
	}
	if err := f.play.FinishEvent(f.ctx, "lbr", f.admin); err != nil {
		t.Fatal(err)
	}
	board, err = f.play.Leaderboard(f.ctx, "lbr", nil)
	if err != nil || board[0].RatingCount != 1 || *board[0].AverageRating != 10 {
		t.Fatalf("frozen score = %+v, %v", board, err)
	}
	public, err := json.Marshal(f.view(f.alice))
	if err != nil || strings.Contains(string(public), historicalProof) {
		t.Fatalf("proof in public response: %s (%v)", public, err)
	}
	export, err := f.play.Export(f.ctx, "lbr", f.admin)
	if err != nil || !strings.Contains(string(export), historicalProof) || !strings.Contains(string(export), `"overridePoints": 0`) {
		t.Fatalf("archive missed proof or adjustment: %s (%v)", export, err)
	}
}

func TestConcurrentGrantIsOnePocketItem(t *testing.T) {
	f := newFixture(t)
	if _, err := f.events.Join(f.ctx, f.admin, "lbr", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.events.Update(f.ctx, f.admin, "lbr", api.UpdateEventRequest{Settings: &api.EventSettings{StartSpins: 1}}); err != nil {
		t.Fatal(err)
	}
	req := api.GrantItemRequest{
		RequestID: "32ad7502-b100-4161-a472-9391f4bd547b", TargetUserID: f.admin.ID,
		DefID: "reroll", Reason: "Причина для экспорта",
	}
	if _, _, err := f.play.GrantItem(f.ctx, "lbr", f.alice, req); !errors.Is(err, events.ErrForbidden) {
		t.Fatalf("non-judge grant = %v", err)
	}
	var wg sync.WaitGroup
	type result struct {
		response api.GrantItemResponse
		created  bool
		err      error
	}
	results := make([]result, 2)
	for i := range results {
		wg.Go(func() {
			results[i].response, results[i].created, results[i].err = f.play.GrantItem(f.ctx, "lbr", f.admin, req)
		})
	}
	wg.Wait()
	first, second := results[0], results[1]
	if first.err != nil || second.err != nil || first.created == second.created ||
		first.response.Item.ID != second.response.Item.ID || first.response.ActivityID != second.response.ActivityID || first.response.ActivityID == 0 {
		t.Fatalf("concurrent grants = %+v", results)
	}
	v, err := f.play.Player(f.ctx, "lbr", &auth.User{ID: f.bob.ID}, f.admin.ID)
	if err != nil || len(v.Pocket) != 1 || v.Pocket[0].CanUse {
		t.Fatalf("view before spin = %+v, %v", v.Pocket, err)
	}
	f.spin(f.admin, "reflex")
	if v, err := f.play.Use(f.ctx, "lbr", f.admin, first.response.Item.ID); err != nil || len(v.Pocket) != 0 || v.Turn.Current.Kind != "spin_items" {
		t.Fatalf("granted reroll = %+v, %v", v, err)
	}
	changed := req
	changed.Reason = "Другой запрос"
	if _, _, err := f.play.GrantItem(f.ctx, "lbr", f.admin, changed); !errors.Is(err, events.ErrConflict) {
		t.Fatalf("reused key = %v", err)
	}
	export, err := f.play.Export(f.ctx, "lbr", f.admin)
	if err != nil || !strings.Contains(string(export), req.Reason) {
		t.Fatalf("grant audit missing: %v", err)
	}
}

func TestFrozenLegacyProofIsArchiveOnly(t *testing.T) {
	f := newFixture(t)
	eventID, err := f.play.EventID(f.ctx, "lbr")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.play.FinishEvent(f.ctx, "lbr", f.admin); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"leaderboard":[],"players":{"2":{"history":[{"id":42,"proof":"https://example.test/only-frozen"}]}}}`)
	if _, err := f.st.Pool.Exec(f.ctx, "UPDATE event_states SET frozen = $2 WHERE event_id = $1", eventID, raw); err != nil {
		t.Fatal(err)
	}
	v, err := f.play.Player(f.ctx, "lbr", nil, 2)
	if err != nil || len(v.History) != 1 || v.History[0].Rating != nil || v.History[0].Effects != nil {
		t.Fatalf("legacy response = %+v, %v", v, err)
	}
	export, err := f.play.Export(f.ctx, "lbr", f.admin)
	if err != nil || !strings.Contains(string(export), `"42": "https://example.test/only-frozen"`) {
		t.Fatalf("frozen proof missed in archive: %s, %v", export, err)
	}
}

func TestActivityCalendarAndCursor(t *testing.T) {
	f := newFixture(t)
	id, err := f.play.EventID(f.ctx, "lbr")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 5, 21, 0, 0, 0, time.UTC) // midnight in Moscow
	for i := -1; i < 53; i++ {
		at := start.Add(time.Duration(i) * time.Second)
		if i == 52 {
			at = start.Add(24 * time.Hour)
		}
		if _, err := f.st.Pool.Exec(f.ctx, "INSERT INTO activity (event_id, kind, message, created_at) VALUES ($1, 'test', 'record', $2)", id, at); err != nil {
			t.Fatal(err)
		}
	}
	stats, err := f.play.ActivityStats(f.ctx, "lbr", "2026-12-06")
	if err != nil || stats.TimeZone != "Europe/Moscow" || stats.Count != 52 {
		t.Fatalf("Moscow stats = %+v, %v", stats, err)
	}
	first, err := f.play.ActivityPage(f.ctx, "lbr", 50, nil)
	if err != nil || len(first) != 50 {
		t.Fatalf("first page = %d, %v", len(first), err)
	}
	second, err := f.play.ActivityPage(f.ctx, "lbr", 50, &first[49].ID)
	if err != nil || len(second) != 4 || second[0].ID >= first[49].ID {
		t.Fatalf("second page = %+v, %v", second, err)
	}
	settings := api.EventSettings{StartSpins: 1, JournalTimeZone: "UTC"}
	if _, err := f.events.Update(f.ctx, f.admin, "lbr", api.UpdateEventRequest{Settings: &settings}); err != nil {
		t.Fatal(err)
	}
	settings.JournalTimeZone = "" // a client built before the journal setting
	if _, err := f.events.Update(f.ctx, f.admin, "lbr", api.UpdateEventRequest{Settings: &settings}); err != nil {
		t.Fatal(err)
	}
	stats, err = f.play.ActivityStats(f.ctx, "lbr", "2026-12-06")
	if err != nil || stats.Count != 1 || stats.TimeZone != "UTC" {
		t.Fatalf("UTC stats after legacy settings update = %+v, %v", stats, err)
	}
}
