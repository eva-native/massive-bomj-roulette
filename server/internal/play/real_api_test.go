package play

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eva-native/massive-bomj-roulette/server/internal/api"
	"github.com/eva-native/massive-bomj-roulette/server/internal/auth"
	"github.com/eva-native/massive-bomj-roulette/server/internal/events"
	"github.com/eva-native/massive-bomj-roulette/server/internal/store/db"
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

func TestConcurrentJudgesCanOnlyDecideReportOnce(t *testing.T) {
	f := newFixture(t)
	isJudge := true
	if _, err := f.events.UpdateMember(f.ctx, f.admin, "lbr", f.bob.ID, api.UpdateMemberRequest{IsJudge: &isJudge}); err != nil {
		t.Fatal(err)
	}
	f.addGame(f.alice, "Portal", 10, 90, 2024)
	for range 3 {
		f.spin(f.alice, "opaaa")
	}
	turn := f.spin(f.alice, "Portal").View.Turn
	if _, err := f.play.Finish(f.ctx, "lbr", f.alice, turn.Current.ID, api.FinishRequest{
		Outcome: "completed", Hours: 8, Review: "Обзор", Rating: new(8),
	}); err != nil {
		t.Fatal(err)
	}
	queue, err := f.play.Queue(f.ctx, "lbr", f.admin)
	if err != nil || len(queue) != 1 || queue[0].Revision == nil {
		t.Fatalf("queue = %+v, %v", queue, err)
	}
	zero := 0
	accept := api.ConfirmPlaythroughRequest{Accept: true, Revision: queue[0].Revision, PointsOverride: &zero, Reason: "Поправка"}
	reject := api.ConfirmPlaythroughRequest{Accept: false, Revision: queue[0].Revision, Reason: "На доработку"}
	var acceptErr, rejectErr error
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		<-start
		acceptErr = f.play.ConfirmPlaythrough(f.ctx, "lbr", f.admin, queue[0].ID, accept)
	})
	wg.Go(func() {
		<-start
		rejectErr = f.play.ConfirmPlaythrough(f.ctx, "lbr", f.bob, queue[0].ID, reject)
	})
	close(start)
	wg.Wait()
	var wantKind string
	switch {
	case acceptErr == nil && errors.Is(rejectErr, events.ErrConflict):
		wantKind = "confirm"
	case rejectErr == nil && errors.Is(acceptErr, events.ErrConflict):
		wantKind = "reject"
	default:
		t.Fatalf("accept = %v, reject = %v", acceptErr, rejectErr)
	}
	rows, err := f.play.Activity(f.ctx, "lbr", 2)
	if err != nil || len(rows) != 2 || rows[0].Kind != wantKind || rows[1].Kind != "finish" {
		t.Fatalf("activity after two decisions = %+v, %v", rows, err)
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
	f.spin(f.admin, "ne_shturm")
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

func TestGrantAllKindsAndPreserveIndependentSteps(t *testing.T) {
	f := newFixture(t)
	f.addGame(f.bob, "Portal", 10, 90, 2024)
	event, err := f.events.Get(f.ctx, "lbr", f.admin)
	if err != nil {
		t.Fatal(err)
	}
	event.Settings.Weights["borrow_game"] = 0
	if _, err := f.events.Update(f.ctx, f.admin, "lbr", api.UpdateEventRequest{Settings: &event.Settings}); err != nil {
		t.Fatal(err)
	}
	defs, err := f.events.Items(f.ctx, "lbr")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range defs {
		if !d.Grantable {
			t.Fatalf("non-archived definition not available for grant: %+v", d)
		}
	}
	f.spin(f.alice, "opaaa")
	grant := func(n string, target int64, def string) api.GrantItemRequest {
		return api.GrantItemRequest{
			RequestID:    "32ad7502-b100-4161-a472-9391f4bd547" + n,
			TargetUserID: target, DefID: def, Reason: "Выдано по решению судьи",
		}
	}
	give := func(req api.GrantItemRequest, placement string) api.GrantItemResponse {
		t.Helper()
		out, created, err := f.play.GrantItem(f.ctx, "lbr", f.admin, req)
		if err != nil || !created || out.Item.Placement != placement {
			t.Fatalf("grant %s = %+v, created %v, %v", req.DefID, out, created, err)
		}
		return out
	}
	borrow := grant("1", f.alice.ID, "borrow_game")
	first := give(borrow, "pending")
	give(grant("2", f.alice.ID, "retro_vibe"), "pending")
	give(grant("3", f.bob.ID, "smuta"), "pending")
	if _, _, err := f.play.GrantItem(f.ctx, "lbr", f.admin, grant("4", f.bob.ID, "smuta")); !errors.Is(err, events.ErrConflict) {
		t.Fatalf("duplicate once-per-player grant = %v", err)
	}
	if _, _, err := f.play.GrantItem(f.ctx, "lbr", f.admin, grant("5", f.alice.ID, "johnny")); err == nil {
		t.Fatal("archived grant succeeded")
	}
	if _, _, err := f.play.GrantItem(f.ctx, "lbr", f.admin, grant("6", f.admin.ID, "parachute")); !errors.Is(err, events.ErrConflict) {
		t.Fatalf("nonparticipant grant = %v", err)
	}
	if err := f.play.UndoStep(f.ctx, "lbr", f.admin, f.alice.ID); err != nil {
		t.Fatal(err)
	}
	turn := f.view(f.alice).Turn
	if turn.Receipt != nil || len(turn.Items) != 2 || len(turn.Steps) != 6 || turn.Steps[3].Kind != "choose_player" {
		t.Fatalf("undo removed an independent item or step: %+v", turn)
	}
	for range 3 {
		f.spin(f.alice, "ne_shturm")
	}
	choice := f.view(f.alice).Turn.Current
	if choice.Kind != "choose_player" {
		t.Fatalf("expected the granted effect's choice: %+v", choice)
	}
	if _, err := f.play.Choose(f.ctx, "lbr", f.alice, choice.ID, f.bob.ID); err != nil {
		t.Fatal(err)
	}
	turn = f.spin(f.alice, "Portal").View.Turn
	if turn.Current.Kind != "play" || !slices.ContainsFunc(turn.Items, func(item api.ItemView) bool {
		return item.DefID == "retro_vibe" && item.Placement == "attached"
	}) {
		t.Fatalf("granted debuff wasn't attached: %+v", turn)
	}
	give(grant("7", f.alice.ID, "parachute"), "pocket")
	if _, _, err := f.play.GrantItem(f.ctx, "lbr", f.admin, grant("8", f.alice.ID, "borrow_game")); !errors.Is(err, events.ErrConflict) || !strings.Contains(err.Error(), "до первой крутки или выбора игры") {
		t.Fatalf("late effect grant = %v", err)
	}
	again, created, err := f.play.GrantItem(f.ctx, "lbr", f.admin, borrow)
	if err != nil || created || !reflect.DeepEqual(first, again) {
		t.Fatalf("grant retry after gameplay started = %+v, %v, %v; want %+v", again, created, err, first)
	}
	raw, err := f.play.Export(f.ctx, "lbr", f.admin)
	if err != nil {
		t.Fatal(err)
	}
	var export exportDoc
	if err := json.Unmarshal(raw, &export); err != nil {
		t.Fatal(err)
	}
	if len(export.Grants) != 4 || len(export.State.Spins) != 5 || !slices.ContainsFunc(export.Grants, func(g exportGrant) bool {
		var saved api.GrantItemRequest
		return json.Unmarshal(g.Request, &saved) == nil && saved == borrow
	}) || !slices.ContainsFunc(export.Activity, func(a api.ActivityEntry) bool {
		return a.ID == first.ActivityID && a.Kind == "grant_item" && strings.Contains(a.Message, first.Item.Name)
	}) {
		t.Fatalf("grant export/journal missing or grant recorded as a spin: %s", raw)
	}
}

func TestSettingsSkipEmptyItemStepsOnSavedTurn(t *testing.T) {
	f := newFixture(t)
	leg := f.addGame(f.alice, "Portal", 10, 90, 2024)
	req := api.GrantItemRequest{
		RequestID: "32ad7502-b100-4161-a472-9391f4bd547b", TargetUserID: f.alice.ID,
		DefID: "pick_item", Reason: "Проверка ручного выбора",
	}
	pick, _, err := f.play.GrantItem(f.ctx, "lbr", f.admin, req)
	if err != nil {
		t.Fatal(err)
	}
	view, err := f.play.Use(f.ctx, "lbr", f.alice, pick.Item.ID)
	if err != nil || view.Turn.Current.Kind != "choose_item" || len(view.Turn.Current.Options) == 0 {
		t.Fatalf("manual item choice = %+v, %v", view.Turn, err)
	}
	choice := view.Turn.Current
	settings := api.EventSettings{}
	update := func() {
		t.Helper()
		if _, err := f.events.Update(f.ctx, f.admin, "lbr", api.UpdateEventRequest{Settings: &settings}); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range f.play.eng.Catalog().All() {
		if !d.Retired {
			settings.Disabled = append(settings.Disabled, d.ID)
		}
	}
	update()
	if _, err := f.play.Choose(f.ctx, "lbr", f.alice, choice.ID, choice.Options[0].ID); !errors.Is(err, events.ErrConflict) {
		t.Fatalf("outdated empty item choice = %v", err)
	}
	if turn := f.view(f.bob).Turn; turn.Current.Kind != "spin_game" || turn.Wheel != nil || turn.Waiting == "" {
		t.Fatalf("empty game wheel should wait at the game step: %+v", turn)
	}
	settings.Disabled = slices.DeleteFunc(settings.Disabled, func(id string) bool { return id == "ne_shturm" })
	update()
	if turn := f.view(f.alice).Turn; turn.Current.Kind != "spin_game" || len(turn.Steps) != 2 || turn.Wheel.Sectors[0].Label != leg.Title {
		t.Fatalf("empty steps returned after settings changed: %+v", turn)
	}
	turn := f.spin(f.alice, leg.Title).View.Turn
	rating := 6
	if _, err := f.play.Finish(f.ctx, "lbr", f.alice, turn.Current.ID, api.FinishRequest{Outcome: "dropped", Hours: 5, Review: "Обзор", Rating: &rating}); err != nil {
		t.Fatal(err)
	}
	if err := f.play.ConfirmGame(f.ctx, "lbr", f.admin, turn.Playthrough.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	if turn := f.view(f.alice).Turn; turn.Current.Kind != "spin_game" || len(turn.Steps) != 2 {
		t.Fatalf("empty drop wheel should be skipped even with an effect enabled: %+v", turn)
	}
	acts, err := f.play.Activity(f.ctx, "lbr", 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, act := range acts {
		if act.Spin != nil && act.Spin.Wheel.Kind != "games" {
			t.Fatalf("unexpected synthetic spin: %+v", act)
		}
	}
}

func TestConcurrentPointGrantCountsOnceAndAppearsInExport(t *testing.T) {
	f := newFixture(t)
	req := api.GrantPointsRequest{
		RequestID: "32ad7502-b100-4161-a472-9391f4bd547b", TargetUserID: f.admin.ID,
		Points: 10, Reason: "Победа в покере",
	}
	send := func(u *auth.User, req api.GrantPointsRequest) error {
		return f.play.GrantPoints(f.ctx, "lbr", u, req)
	}
	if err := send(f.alice, req); !errors.Is(err, events.ErrForbidden) {
		t.Fatalf("non-judge grant = %v", err)
	}
	if err := send(f.admin, req); !errors.Is(err, events.ErrConflict) {
		t.Fatalf("grant to a judge who does not play = %v", err)
	}
	if _, err := f.events.Join(f.ctx, f.admin, "lbr", ""); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if err := send(f.admin, req); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	view := f.view(f.admin)
	if view.Points != 10 || len(view.Entries) != 1 || view.Entries[0].Label != "Очки от судьи" {
		t.Fatalf("points ledger = %+v", view.Entries)
	}
	changed := req
	changed.Points++
	if err := send(f.admin, changed); !errors.Is(err, events.ErrConflict) {
		t.Fatalf("changed retry = %v", err)
	}
	raw, err := f.play.Export(f.ctx, "lbr", f.admin)
	if err != nil {
		t.Fatal(err)
	}
	var doc exportDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	grants := doc.State.PointGrants
	if len(grants) != 1 || int64(grants[0].Judge) != f.admin.ID || grants[0].Reason != req.Reason {
		t.Fatalf("point grants in export = %+v", grants)
	}
	var count int
	for _, row := range doc.Activity {
		if row.Kind == "grant_points" {
			count++
			if row.PointsDelta == nil || *row.PointsDelta != 10 {
				t.Fatalf("journal row = %+v", row)
			}
		}
	}
	if count != 1 {
		t.Fatalf("point grants in journal = %d", count)
	}
}

func TestPrivatePoolSpinKeepsOtherSectorsOutOfPublicViews(t *testing.T) {
	f := newFixture(t)
	if _, err := f.events.Update(f.ctx, f.admin, "lbr", api.UpdateEventRequest{Settings: &api.EventSettings{}}); err != nil {
		t.Fatal(err)
	}
	f.addGame(f.alice, "Обычная игра", 5, 90, 2024)
	f.spin(f.alice, "smuta")
	f.spin(f.alice, "ne_shturm")
	f.spin(f.alice, "ne_shturm")
	before := f.view(f.alice)
	if !before.Turn.PrivateGamePool || before.Turn.Wheel != nil || before.Turn.Waiting == "" {
		t.Fatalf("empty private pool = %+v", before.Turn)
	}
	for _, entry := range []struct {
		title  string
		rating int
	}{{"Выпавшая игра", 90}, {"Секретный сектор", 17}} {
		if _, err := f.events.AddGame(f.ctx, f.admin, "lbr", api.GameInput{
			Title: entry.title, HLTBHours: 9, Rating: entry.rating, Year: 2024, SpecialKey: "smuta",
		}); err != nil {
			t.Fatal(err)
		}
	}
	view, err := f.play.Player(f.ctx, "lbr", nil, f.alice.ID)
	if err != nil || view.Turn.Wheel == nil || len(view.Turn.Wheel.Sectors) != 2 {
		t.Fatalf("public wheel = %+v, %v", view.Turn, err)
	}
	for _, sector := range view.Turn.Wheel.Sectors {
		if sector.Label != "Скрытая игра" || sector.DefID != "" {
			t.Fatalf("unmasked public sector = %+v", sector)
		}
	}
	spin := f.spin(f.alice, "Выпавшая игра")
	pt := spin.View.Turn.Playthrough
	if spin.Label != "Выпавшая игра" || pt == nil || pt.Game != spin.Label {
		t.Fatalf("private spin result = %+v", spin)
	}
	if pt.CatalogRating == nil || *pt.CatalogRating != 90 || pt.Rating != nil {
		t.Fatalf("expected the catalogue rating and no player rating: %+v", pt)
	}
	rows, err := f.play.Activity(f.ctx, "lbr", 10)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal([]any{spin, rows})
	if err != nil || strings.Contains(string(raw), "Секретный сектор") || strings.Contains(string(raw), `"catalogRating":17`) {
		t.Fatalf("private game leaked: %s (%v)", raw, err)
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
	if err != nil || stats.Count != 52 || stats.TimeZone != "Europe/Moscow" {
		t.Fatalf("Moscow stats after legacy settings update = %+v, %v", stats, err)
	}
}

func TestActivityCalendarAtMidnightTransitions(t *testing.T) {
	for _, tc := range []struct {
		zone, date string
		instants   []string
		count      int64
	}{
		{"America/Sao_Paulo", "2018-11-04", []string{
			"2018-11-04T02:59:59Z", "2018-11-04T03:00:00Z", "2018-11-05T01:59:59Z", "2018-11-05T02:00:00Z",
		}, 2},
		{"Pacific/Apia", "2011-12-30", []string{"2011-12-30T09:59:59Z", "2011-12-30T10:00:00Z"}, 0},
		{"America/St_Johns", "2006-10-29", []string{"2006-10-29T02:30:59Z", "2006-10-29T02:31:00Z", "2006-10-29T03:30:00Z"}, 2},
		{"CET", "2026-07-01", []string{"2026-06-30T22:00:00Z", "2026-07-01T22:00:00Z"}, 1},
		{"Europe/Moscow", "2026-11-16", []string{"2026-11-15T20:59:59Z", "2026-11-15T21:00:00Z", "2026-11-16T21:00:00Z"}, 1},
	} {
		t.Run(tc.zone, func(t *testing.T) {
			loc, err := time.LoadLocation(tc.zone)
			if err != nil {
				t.Fatal(err)
			}
			day, err := time.Parse(time.DateOnly, tc.date)
			if err != nil {
				t.Fatal(err)
			}
			starts, ends := journalDayRanges(day, loc)
			var count int64
			for _, value := range tc.instants {
				at, err := time.Parse(time.RFC3339, value)
				if err != nil {
					t.Fatal(err)
				}
				for i, start := range starts {
					if !at.Before(start) && at.Before(ends[i]) {
						count++
					}
				}
			}
			if count != tc.count {
				t.Fatalf("count = %d; want %d", count, tc.count)
			}
		})
	}
}

func luckyChoice(t *testing.T, f *fixture) (api.Game, api.Game, int64) {
	t.Helper()
	if _, err := f.events.Update(f.ctx, f.admin, "lbr", api.UpdateEventRequest{Settings: &api.EventSettings{StartSpins: 1}}); err != nil {
		t.Fatal(err)
	}
	a := f.addGame(f.alice, "Первый вариант", 5, 90, 2024)
	b := f.addGame(f.alice, "Второй вариант", 5, 90, 2024)
	spin := f.spin(f.alice, "lucky_wheel")
	f.spin(f.alice, "ne_shturm")
	f.spin(f.alice, "ne_shturm")
	v, err := f.play.Use(f.ctx, "lbr", f.alice, spin.View.Pocket[0].ID)
	if err != nil || v.Turn.Current.Kind != "choose_game" || len(v.Turn.Current.Options) != 2 {
		t.Fatalf("choice = %+v, %v", v.Turn, err)
	}
	return a, b, v.Turn.Current.ID
}

func TestPendingChoiceProtectsGamesFromConcurrentDeletion(t *testing.T) {
	f := newFixture(t)
	a, b, step := luckyChoice(t, f)
	if err := f.events.DeleteGame(f.ctx, f.alice, "lbr", b.ID); !errors.Is(err, events.ErrConflict) {
		t.Fatalf("delete pending option: %v", err)
	}
	var selected api.PlayerView
	var chooseErr, deleteErr error
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		<-start
		selected, chooseErr = f.play.Choose(f.ctx, "lbr", f.alice, step, a.ID)
	})
	wg.Go(func() {
		<-start
		deleteErr = f.events.DeleteGame(f.ctx, f.alice, "lbr", a.ID)
	})
	close(start)
	wg.Wait()
	if chooseErr != nil || !errors.Is(deleteErr, events.ErrConflict) || selected.Turn.Playthrough.GameID != a.ID {
		t.Fatalf("choice and delete: game=%+v choose=%v delete=%v", selected.Turn, chooseErr, deleteErr)
	}
	if err := f.events.DeleteGame(f.ctx, f.alice, "lbr", b.ID); err != nil {
		t.Fatalf("delete unchosen historical option: %v", err)
	}
}

func TestLuckyChoiceRecoversDeletedLegacyOptions(t *testing.T) {
	f := newFixture(t)
	a, b, step := luckyChoice(t, f)
	f.addGame(f.bob, "Чужая игра", 5, 90, 2024)
	eventID, err := f.play.EventID(f.ctx, "lbr")
	if err != nil {
		t.Fatal(err)
	}
	// Bypass the new application guard to reproduce a state saved by the old API.
	if _, err := f.st.DeleteGame(f.ctx, db.DeleteGameParams{ID: a.ID, EventID: eventID}); err != nil {
		t.Fatal(err)
	}
	v := f.view(f.alice)
	if len(v.Turn.Current.Options) != 1 || v.Turn.Current.Options[0].ID != b.ID {
		t.Fatalf("remaining options = %+v", v.Turn.Current.Options)
	}
	if _, err := f.play.Choose(f.ctx, "lbr", f.alice, step, a.ID); !errors.Is(err, events.ErrConflict) {
		t.Fatalf("stale choice: %v", err)
	}
	if _, err := f.st.DeleteGame(f.ctx, db.DeleteGameParams{ID: b.ID, EventID: eventID}); err != nil {
		t.Fatal(err)
	}
	v = f.view(f.alice)
	if v.Turn.Waiting == "" || len(v.Turn.Current.Options) != 0 {
		t.Fatalf("should await a game in own pool: %+v", v.Turn)
	}
	c := f.addGame(f.alice, "Новый вариант", 5, 90, 2024)
	v = f.view(f.alice)
	if v.Turn.Current.ID != step || v.Turn.Waiting != "" || len(v.Turn.Current.Options) != 1 || v.Turn.Current.Options[0].ID != c.ID {
		t.Fatalf("recovered step = %+v", v.Turn)
	}
	v, err = f.play.Choose(f.ctx, "lbr", f.alice, step, c.ID)
	if err != nil || v.Turn.Playthrough.GameID != c.ID {
		t.Fatalf("recovered choice = %+v, %v", v.Turn, err)
	}
}

func TestLuckyChoiceRecoversDeletedAlphabetOption(t *testing.T) {
	f := newFixture(t)
	if _, err := f.events.Update(f.ctx, f.admin, "lbr", api.UpdateEventRequest{Settings: &api.EventSettings{StartSpins: 3}}); err != nil {
		t.Fatal(err)
	}
	f.addGame(f.alice, "Apple", 5, 90, 2024)
	ant := f.addGame(f.alice, "Ant", 5, 90, 2024)
	boat := f.addGame(f.alice, "Boat", 5, 90, 2024)
	f.addGame(f.bob, "Apricot", 5, 90, 2024)
	f.spin(f.alice, "alphabet")
	f.spin(f.alice, "lucky_wheel")
	f.spin(f.alice, "ne_shturm")
	v := f.spin(f.alice, "Apple").View
	for _, defID := range []string{"alphabet", "lucky_wheel"} {
		var id int64
		for _, item := range v.Pocket {
			if item.DefID == defID {
				id = item.ID
				break
			}
		}
		var err error
		v, err = f.play.Use(f.ctx, "lbr", f.alice, id)
		if err != nil {
			t.Fatalf("use %s: %v", defID, err)
		}
	}
	step := v.Turn.Current
	if step.Kind != "choose_game" || len(step.Options) != 1 || step.Options[0].ID != ant.ID {
		t.Fatalf("filtered choice = %+v", step)
	}
	eventID, err := f.play.EventID(f.ctx, "lbr")
	if err != nil {
		t.Fatal(err)
	}
	// Bypass the current deletion guard to reproduce a state saved by the old API.
	if _, err := f.st.DeleteGame(f.ctx, db.DeleteGameParams{ID: ant.ID, EventID: eventID}); err != nil {
		t.Fatal(err)
	}
	v = f.view(f.alice)
	if v.Turn.Waiting == "" || len(v.Turn.Current.Options) != 0 {
		t.Fatalf("expected to wait for eligible games: %+v", v.Turn)
	}
	arrow := f.addGame(f.alice, "arrow", 5, 90, 2024)
	v = f.view(f.alice)
	if v.Turn.Waiting != "" || v.Turn.Current.ID != step.ID ||
		len(v.Turn.Current.Options) != 1 || v.Turn.Current.Options[0].ID != arrow.ID {
		t.Fatalf("choice after adding a game on the same letter = %+v", v.Turn)
	}
	if _, err := f.play.Choose(f.ctx, "lbr", f.alice, step.ID, boat.ID); err == nil {
		t.Fatal("choosing a game on a different letter succeeded")
	}
	v, err = f.play.Choose(f.ctx, "lbr", f.alice, step.ID, arrow.ID)
	if err != nil || v.Turn.Playthrough.GameID != arrow.ID {
		t.Fatalf("recovered choice = %+v, %v", v.Turn, err)
	}
}

func TestExportNormalizesLegacySpinSettings(t *testing.T) {
	f := newFixture(t)
	const webhook = "https://discord.com/api/webhooks/1/secret"
	if _, err := f.st.Pool.Exec(f.ctx, `UPDATE events SET settings = $1 WHERE slug = 'lbr'`, []byte(`{
		"startSpins": 1,
		"spinsByHours": [{"minHours": 0, "spins": 1}, {"minHours": 20, "spins": 3}],
		"journalTimeZone": "UTC",
		"webhookUrl": "`+webhook+`"
	}`)); err != nil {
		t.Fatal(err)
	}
	detail, err := f.events.Get(f.ctx, "lbr", f.admin)
	if err != nil {
		t.Fatal(err)
	}
	tiers := []api.SpinsRow{{MinHours: 0, Spins: 2}, {MinHours: 10, Spins: 4}, {MinHours: 21, Spins: 6}}
	if detail.Settings.StartSpins != 3 || !reflect.DeepEqual(detail.Settings.SpinsByHours, tiers) ||
		detail.Settings.WebhookURL != webhook {
		t.Fatalf("event API settings = %+v", detail.Settings)
	}
	raw, err := f.play.Export(f.ctx, "lbr", f.admin)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "webhookUrl") || strings.Contains(string(raw), webhook) {
		t.Fatal("export contains the webhook URL")
	}
	var doc exportDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	want := detail.Settings
	want.WebhookURL = ""
	if !reflect.DeepEqual(doc.Event.Settings, want) {
		t.Fatalf("export settings = %+v, want %+v", doc.Event.Settings, want)
	}
}

func TestExportReadsGrantAndCatalogInOneSnapshot(t *testing.T) {
	f := newFixture(t)
	if _, err := f.events.Update(f.ctx, f.admin, "lbr", api.UpdateEventRequest{Settings: &api.EventSettings{StartSpins: 1}}); err != nil {
		t.Fatal(err)
	}
	f.spin(f.alice, "ne_shturm") // persist the initial turns before starting the export

	var granted api.GrantItemResponse
	_, err := f.play.readWith(f.ctx, "lbr", f.admin, func(ss *session) error {
		// Commit writes from separate connections after the export has read
		// membership, the catalog and state, but before reading journal/audit.
		f.addGame(f.alice, "Новая игра", 10, 90, 2024)
		f.spin(f.alice, "ne_shturm")
		f.spin(f.alice, "ne_shturm")
		f.spin(f.alice, "Новая игра")
		var err error
		granted, _, err = f.play.GrantItem(f.ctx, "lbr", f.admin, api.GrantItemRequest{
			RequestID: "32ad7502-b100-4161-a472-9391f4bd547b", TargetUserID: f.alice.ID,
			DefID: "parachute", Reason: "Выдано во время экспорта",
		})
		if err != nil {
			return err
		}
		doc, err := f.play.exportSnapshot(f.ctx, ss)
		if err != nil {
			return err
		}
		if len(doc.Games) != 0 || len(doc.State.Playthroughs) != 0 || len(doc.State.Items) != 1 ||
			len(doc.Grants) != 0 || len(doc.Activity) != 1 {
			t.Fatalf("mixed export: %+v", doc)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.play.Export(f.ctx, "lbr", f.admin)
	if err != nil {
		t.Fatal(err)
	}
	var doc exportDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Games) != 1 || len(doc.State.Playthroughs) != 1 || len(doc.State.Items) != 4 ||
		doc.State.Items[3].ID != granted.Item.ID || len(doc.Grants) != 1 ||
		len(doc.Activity) != 5 || doc.Activity[0].ID != granted.ActivityID {
		t.Fatalf("fresh export did not include complete writes: %+v", doc)
	}
}
