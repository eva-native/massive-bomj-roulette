package httpapi

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eva-native/massive-bomj-roulette/server/internal/api"
	"github.com/eva-native/massive-bomj-roulette/server/internal/game"
)

// firstPicker always stops the wheel on the first sector.
type firstPicker struct{}

func (firstPicker) Pick(game.WheelKind, []game.Sector) (int, error) { return 0, nil }

var testPicker game.Picker = firstPicker{}

func spinAndReceive(c *client, event string, stepID int64) api.PlayerView {
	var res api.SpinResult
	c.do("POST", event+"/steps/"+itoa(stepID)+"/spin", nil, http.StatusOK, &res)
	if receipt := res.View.Turn.Receipt; receipt != nil {
		var view api.PlayerView
		c.do("POST", event+"/spins/"+itoa(receipt.SpinID)+"/acknowledge", nil, http.StatusOK, &view)
		return view
	}
	return res.View
}

func TestPlayAPIAndStream(t *testing.T) {
	srv, _ := newTestServer(t)
	judge := newClient(t, srv.URL, "Alice") // admin → creates the event and judges it
	bob := newClient(t, srv.URL, "Bob")

	var ev api.EventDetail
	judge.do("POST", "/api/events", api.CreateEventRequest{Title: "ЛБР", Slug: "lbr"}, http.StatusCreated, &ev)
	bob.do("POST", "/api/events/lbr/join", nil, http.StatusOK, &ev)
	bob.do("POST", "/api/events/lbr/games", api.GameInput{Title: "G", HLTBHours: 10, Rating: 80, Year: 2015}, http.StatusCreated, nil)
	var bobID int64
	for _, m := range ev.Members {
		if m.Name == "Bob" {
			bobID = m.UserID
		}
	}

	// Subscribe to the stream before acting.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/events/lbr/stream", nil)
	resp, err := http.DefaultClient.Do(req) //nolint:bodyclose // closed by the defer below
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("stream content type = %q", ct)
	}
	lines := make(chan string, 16)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()

	var v api.PlayerView
	bob.do("GET", "/api/events/lbr/players/"+itoa(bobID), nil, http.StatusOK, &v)
	if !v.CanAct || v.Turn.Current.Kind != "spin_items" {
		t.Fatalf("bob's turn = %+v", v.Turn)
	}
	anon := newClient(t, srv.URL, "")
	anon.do("POST", "/api/events/lbr/steps/"+itoa(v.Turn.Current.ID)+"/spin", nil, http.StatusUnauthorized, nil)
	judge.do("POST", "/api/events/lbr/steps/"+itoa(v.Turn.Current.ID)+"/spin", nil, http.StatusForbidden, nil)

	var res api.SpinResult
	bob.do("POST", "/api/events/lbr/steps/"+itoa(v.Turn.Current.ID)+"/spin", nil, http.StatusOK, &res)
	if res.Label == "" || res.View.Turn.Steps[0].Result != res.Label {
		t.Fatalf("spin = %+v", res)
	}
	// Spinning the same step again is a conflict.
	bob.do("POST", "/api/events/lbr/steps/"+itoa(v.Turn.Current.ID)+"/spin", nil, http.StatusConflict, nil)
	receipt := res.View.Turn.Receipt
	if receipt == nil || res.View.Turn.Wheel != nil || res.View.Turn.Current != nil {
		t.Fatalf("receipt must hide the next wheel: %+v", res.View.Turn)
	}
	bob.do("POST", "/api/events/lbr/steps/"+itoa(res.View.Turn.Steps[1].ID)+"/spin", nil, http.StatusConflict, nil)
	var reloaded api.PlayerView
	bob.do("GET", "/api/events/lbr/players/"+itoa(bobID), nil, http.StatusOK, &reloaded)
	if reloaded.Turn.Receipt == nil || reloaded.Turn.Receipt.SpinID != receipt.SpinID {
		t.Fatalf("lost receipt on reload: %+v", reloaded.Turn)
	}
	ack := "/api/events/lbr/spins/" + itoa(receipt.SpinID) + "/acknowledge"
	judge.do("POST", ack, nil, http.StatusForbidden, nil)
	var acknowledged api.PlayerView
	bob.do("POST", ack, nil, http.StatusOK, &acknowledged)
	bob.do("POST", ack, nil, http.StatusOK, nil)
	if acknowledged.Turn.Receipt != nil || acknowledged.Turn.Wheel == nil {
		t.Fatalf("acknowledging must reveal the next wheel: %+v", acknowledged.Turn)
	}

	waitFor(t, lines, "event: change")

	var acts []api.ActivityEntry
	anon.do("GET", "/api/events/lbr/activity", nil, http.StatusOK, &acts)
	if len(acts) != 1 || !strings.Contains(acts[0].Message, "Bob крутит") {
		t.Fatalf("activity = %+v", acts)
	}
	var board []api.LeaderboardRow
	anon.do("GET", "/api/events/lbr/leaderboard", nil, http.StatusOK, &board)
	if len(board) != 1 || board[0].Player.Name != "Bob" {
		t.Fatalf("leaderboard = %+v", board)
	}
	bob.do("GET", "/api/events/lbr/queue", nil, http.StatusForbidden, nil)
	judge.do("GET", "/api/events/lbr/queue", nil, http.StatusOK, nil)
}

func waitFor(t *testing.T, lines <-chan string, want string) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				t.Fatalf("stream closed before %q", want)
			}
			if l == want {
				return
			}
		case <-timeout:
			t.Fatalf("no %q on the stream", want)
		}
	}
}

func TestVampirismTargetLocksOnPlayerAction(t *testing.T) {
	srv, _ := newTestServer(t)
	judge := newClient(t, srv.URL, "Alice")
	bob := newClient(t, srv.URL, "Bob")
	other := newClient(t, srv.URL, "Charlie")
	const event = "/api/events/vampirism"
	var ev api.EventDetail
	judge.do("POST", "/api/events", api.CreateEventRequest{Title: "ЛБР", Slug: "vampirism"}, http.StatusCreated, &ev)
	judge.do("POST", event+"/join", nil, http.StatusOK, nil)
	bob.do("POST", event+"/join", nil, http.StatusOK, nil)
	other.do("POST", event+"/join", nil, http.StatusOK, &ev)
	ids := map[string]int64{}
	for _, m := range ev.Members {
		ids[m.Name] = m.UserID
	}
	var defs []api.ItemDef
	judge.do("GET", event+"/items", nil, http.StatusOK, &defs)
	for _, d := range defs {
		if d.ID != "vampirism" {
			ev.Settings.Disabled = append(ev.Settings.Disabled, d.ID)
		}
	}
	judge.do("PATCH", event, api.UpdateEventRequest{Settings: &ev.Settings}, http.StatusOK, nil)

	for _, tc := range []struct {
		name, target string
		owner        *client
	}{
		{"Bob", "Alice", bob},
		{"Alice", "Bob", judge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner := *tc.owner
			owner.t = t
			board := event + "/players/" + itoa(ids[tc.name])
			var view api.PlayerView
			owner.do("POST", event+"/games", api.GameInput{Title: tc.name + "'s game", HLTBHours: 10, Rating: 80, Year: 2015}, http.StatusCreated, nil)
			owner.do("GET", board, nil, http.StatusOK, &view)
			for view.Turn.Current.Kind == "spin_items" {
				view = spinAndReceive(&owner, event, view.Turn.Current.ID)
			}
			view = spinAndReceive(&owner, event, view.Turn.Current.ID)
			item := event + "/items/" + itoa(view.Pocket[0].ID)
			owner.do("POST", item+"/use", nil, http.StatusOK, nil)
			original := api.InputRequest{Values: map[string]any{"opponent": ids[tc.target]}}
			replacement := api.InputRequest{Values: map[string]any{"opponent": ids["Charlie"]}}
			owner.do("POST", item+"/input", original, http.StatusNoContent, nil)
			checkTarget := func(target int64) {
				t.Helper()
				owner.do("GET", board, nil, http.StatusOK, &view)
				got := view.Turn.Items[0]
				if got.Fields[0].Value != float64(target) || !got.Locked {
					t.Fatalf("reloaded item = %+v, want locked target %d", got, target)
				}
			}
			owner.do("POST", item+"/input", replacement, http.StatusConflict, nil)
			checkTarget(ids[tc.target])
			var before, confirmed, after []api.LeaderboardRow
			owner.do("GET", event+"/leaderboard", nil, http.StatusOK, &before)
			judge.do("POST", item+"/confirm", api.ConfirmRequest{Accept: true}, http.StatusNoContent, nil)
			owner.do("GET", event+"/leaderboard", nil, http.StatusOK, &confirmed)
			owner.do("POST", item+"/input", replacement, http.StatusConflict, nil)
			checkTarget(ids[tc.target])
			owner.do("GET", event+"/leaderboard", nil, http.StatusOK, &after)
			points := func(rows []api.LeaderboardRow, name string) int {
				t.Helper()
				for _, row := range rows {
					if row.Player.Name == name {
						return row.Points
					}
				}
				t.Fatalf("no leaderboard entry for %s", name)
				return 0
			}
			for name, delta := range map[string]int{tc.name: 3, tc.target: -3, "Charlie": 0} {
				want := points(before, name) + delta
				if got := points(confirmed, name); got != want || points(after, name) != want {
					t.Fatalf("%s's confirmed score = %d, after refused input = %d; want %d", name, got, points(after, name), want)
				}
			}
			bob.do("PATCH", item+"/input", replacement, http.StatusForbidden, nil)
			judge.do("PATCH", item+"/input", replacement, http.StatusNoContent, nil)
			checkTarget(ids["Charlie"])
			judge.do("POST", item+"/confirm", api.ConfirmRequest{Accept: false}, http.StatusNoContent, nil)
			owner.do("POST", item+"/input", original, http.StatusNoContent, nil)
			checkTarget(ids[tc.target])
		})
	}
}

func TestGameRejectionReasonAPI(t *testing.T) {
	srv, _ := newTestServer(t)
	judge := newClient(t, srv.URL, "Alice")
	bob := newClient(t, srv.URL, "Bob")
	var ev api.EventDetail
	judge.do("POST", "/api/events", api.CreateEventRequest{Title: "ЛБР", Slug: "lbr"}, http.StatusCreated, &ev)
	bob.do("POST", "/api/events/lbr/join", nil, http.StatusOK, &ev)
	bob.do("POST", "/api/events/lbr/games", api.GameInput{Title: "G", HLTBHours: 10, Rating: 80, Year: 2015}, http.StatusCreated, nil)
	var id int64
	for _, m := range ev.Members {
		if m.Name == "Bob" {
			id = m.UserID
		}
	}
	path := "/api/events/lbr/players/" + itoa(id)
	var v api.PlayerView
	bob.do("GET", path, nil, http.StatusOK, &v)
	for v.Turn.Current.Kind != "play" {
		v = spinAndReceive(bob, "/api/events/lbr", v.Turn.Current.ID)
	}
	stepPath := "/api/events/lbr/steps/" + itoa(v.Turn.Current.ID) + "/finish"
	req := api.FinishRequest{Outcome: "completed", Hours: 8, Review: "Обзор"}
	bob.do("POST", stepPath, req, http.StatusBadRequest, nil)
	req.Rating = new(8)
	bob.do("POST", stepPath, req, http.StatusOK, &v)
	confirmPath := "/api/events/lbr/playthroughs/" + itoa(v.Turn.Playthrough.ID) + "/confirm"
	bob.do("POST", confirmPath, api.ConfirmRequest{Reason: "Причина"}, http.StatusForbidden, nil)
	judge.do("POST", confirmPath, api.ConfirmRequest{Reason: strings.Repeat("я", 501)}, http.StatusBadRequest, nil)
	judge.do("POST", confirmPath, api.ConfirmRequest{Reason: "  Исправьте время  "}, http.StatusNoContent, nil)
	bob.do("GET", path, nil, http.StatusOK, &v)
	if !v.Turn.Playthrough.Rejected || v.Turn.Playthrough.RejectReason != "Исправьте время" {
		t.Fatalf("reason: %+v", v.Turn.Playthrough)
	}
	v = api.PlayerView{} // Optional JSON fields are absent once the rejection is cleared.
	bob.do("POST", stepPath, req, http.StatusOK, &v)
	if v.Turn.Playthrough.Rejected || v.Turn.Playthrough.RejectReason != "" {
		t.Fatalf("resubmission: %+v", v.Turn.Playthrough)
	}
}

func TestEditReviewAPI(t *testing.T) {
	srv, _ := newTestServer(t)
	judge := newClient(t, srv.URL, "Alice")
	bob := newClient(t, srv.URL, "Bob")
	other := newClient(t, srv.URL, "Other")
	anon := newClient(t, srv.URL, "")
	var ev api.EventDetail
	judge.do("POST", "/api/events", api.CreateEventRequest{Title: "ЛБР", Slug: "lbr"}, http.StatusCreated, &ev)
	bob.do("POST", "/api/events/lbr/join", nil, http.StatusOK, &ev)
	other.do("POST", "/api/events/lbr/join", nil, http.StatusOK, nil)
	bob.do("POST", "/api/events/lbr/games", api.GameInput{Title: "G", HLTBHours: 10, Rating: 80, Year: 2015}, http.StatusCreated, nil)
	var id int64
	for _, m := range ev.Members {
		if m.Name == "Bob" {
			id = m.UserID
		}
	}
	path := "/api/events/lbr/players/" + itoa(id)
	var v api.PlayerView
	bob.do("GET", path, nil, http.StatusOK, &v)
	for v.Turn.Current.Kind != "play" {
		v = spinAndReceive(bob, "/api/events/lbr", v.Turn.Current.ID)
	}
	bob.do("POST", "/api/events/lbr/steps/"+itoa(v.Turn.Current.ID)+"/finish", api.FinishRequest{Outcome: "completed", Hours: 8, Review: "Обзор", Rating: new(8)}, http.StatusOK, &v)
	ptPath := "/api/events/lbr/playthroughs/" + itoa(v.Turn.Playthrough.ID)
	judge.do("POST", ptPath+"/confirm", api.ConfirmRequest{Accept: true}, http.StatusNoContent, nil)
	req := api.EditReviewRequest{Review: "Исправлено"}
	anon.do("PATCH", ptPath+"/review", req, http.StatusUnauthorized, nil)
	other.do("PATCH", ptPath+"/review", req, http.StatusForbidden, nil)
	bob.do("PATCH", ptPath+"/review", map[string]any{"review": "Исправлено", "hours": 1}, http.StatusBadRequest, nil)
	bob.do("PATCH", ptPath, api.EditPlaythroughRequest{Hours: 1, Review: "Исправлено"}, http.StatusForbidden, nil)
	bob.do("PATCH", ptPath+"/review", req, http.StatusNoContent, nil)
	bob.do("GET", path, nil, http.StatusOK, &v)
	if got := v.History[0]; got.Review != req.Review || got.Hours != 8 || !got.Confirmed {
		t.Fatalf("review edit changed other fields: %+v", got)
	}
	judge.do("POST", "/api/events/lbr/finish", nil, http.StatusNoContent, nil)
	bob.do("PATCH", ptPath+"/review", req, http.StatusConflict, nil)
}
