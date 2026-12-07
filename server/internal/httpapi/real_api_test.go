package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/eva-native/massive-bomj-roulette/server/internal/api"
)

func TestCatalogPreferencesAndMemberProfileAPI(t *testing.T) {
	srv, _ := newTestServer(t)
	judge := newClient(t, srv.URL, "Alice")
	bob := newClient(t, srv.URL, "Bob")
	secondBob := newClient(t, srv.URL, "Bob")
	guest := newClient(t, srv.URL, "")
	const event = "/api/events/lbr"
	const preferences = "/api/me/preferences"
	guest.do("GET", preferences, nil, http.StatusUnauthorized, nil)
	var prefs api.Preferences
	bob.do("PATCH", preferences, map[string]any{"theme": "light", "compact": true}, http.StatusOK, &prefs)
	secondBob.do("PATCH", preferences, map[string]bool{"timerHint": false}, http.StatusOK, &prefs)
	if prefs.Theme != "light" || !prefs.Compact || !prefs.JudgeBadge || prefs.TimerHint {
		t.Fatalf("shared preferences = %+v", prefs)
	}
	judge.do("GET", preferences, nil, http.StatusOK, &prefs)
	if prefs.Theme != "dark" || prefs.Compact || !prefs.TimerHint {
		t.Fatalf("other account's preferences = %+v", prefs)
	}
	bob.do("PATCH", preferences, map[string]string{"theme": "unknown"}, http.StatusBadRequest, nil)

	judge.do("POST", "/api/events", api.CreateEventRequest{Title: "ЛБР", Slug: "lbr"}, http.StatusCreated, nil)
	profile := event + "/members/me/profile"
	bob.do("PATCH", profile, map[string]string{"displayName": "Ник"}, http.StatusForbidden, nil)
	bob.do("POST", event+"/join", nil, http.StatusOK, nil)
	var member api.Member
	bob.do("PATCH", profile, map[string]string{"displayName": " Ник "}, http.StatusOK, &member)
	var player api.PlayerView
	guest.do("GET", event+"/players/"+itoa(member.UserID), nil, http.StatusOK, &player)
	if member.Name != "Bob" || player.Player.Name != "Ник" || player.Player.ID != member.UserID {
		t.Fatalf("member = %+v, player = %+v", member, player.Player)
	}
	bob.do("PATCH", profile, map[string]any{"displayName": nil}, http.StatusOK, &member)
	if member.DisplayName != nil {
		t.Fatalf("reset profile = %+v", member)
	}

	var movie api.Movie
	movies := event + "/movies"
	bob.do("POST", movies, map[string]any{"title": "Интерстеллар", "year": 2014, "rating": 8.7}, http.StatusCreated, &movie)
	edit := movies + "/" + itoa(movie.ID)
	bob.do("PATCH", edit, map[string]string{"title": "Новое название"}, http.StatusOK, &movie)
	if movie.Year == nil || *movie.Year != 2014 || movie.Rating == nil || *movie.Rating != 8.7 {
		t.Fatalf("renamed movie = %+v", movie)
	}
	bob.do("PATCH", edit, map[string]any{"title": "Новое название", "year": nil}, http.StatusOK, &movie)
	var catalog []api.Movie
	guest.do("GET", movies, nil, http.StatusOK, &catalog)
	if len(catalog) != 1 || catalog[0].Year != nil || catalog[0].Rating == nil || *catalog[0].Rating != 8.7 {
		t.Fatalf("shared catalog = %+v", catalog)
	}
	bob.do("PATCH", edit, map[string]any{"title": "Новое название", "rating": 8.71}, http.StatusBadRequest, nil)
	var game api.Game
	input := map[string]any{"title": "Portal", "hltbHours": 3, "rating": 90, "year": 2007, "description": "Головоломка"}
	bob.do("POST", event+"/games", input, http.StatusCreated, &game)
	input["description"] = "текст\x00описания"
	bob.do("PATCH", event+"/games/"+itoa(game.ID), input, http.StatusBadRequest, nil)
	delete(input, "description")
	bob.do("PATCH", event+"/games/"+itoa(game.ID), input, http.StatusOK, &game)
	if game.Description == nil || *game.Description != "Головоломка" {
		t.Fatalf("game description lost: %+v", game)
	}
	judge.do("POST", event+"/finish", nil, http.StatusNoContent, nil)
	bob.do("PATCH", profile, map[string]string{"displayName": "После финиша"}, http.StatusConflict, nil)
}

func TestFinishAPIStillAcceptsLegacyProofWithoutRecordingIt(t *testing.T) {
	srv, _ := newTestServer(t)
	alice := newClient(t, srv.URL, "Alice")
	bob := newClient(t, srv.URL, "Bob")
	const event = "/api/events/lbr"
	var ev api.EventDetail
	alice.do("POST", "/api/events", api.CreateEventRequest{Title: "ЛБР", Slug: "lbr"}, http.StatusCreated, nil)
	bob.do("POST", event+"/join", nil, http.StatusOK, &ev)
	bob.do("POST", event+"/games", api.GameInput{Title: "Portal", HLTBHours: 3, Year: 2007, Rating: 90}, http.StatusCreated, nil)
	var player api.PlayerView
	bob.do("GET", event+"/players/"+itoa(ev.Members[1].UserID), nil, http.StatusOK, &player)
	for player.Turn.Current.Kind != "play" {
		var spin api.SpinResult
		bob.do("POST", event+"/steps/"+itoa(player.Turn.Current.ID)+"/spin", nil, http.StatusOK, &spin)
		player = spin.View
	}
	path := event + "/steps/" + itoa(player.Turn.Current.ID) + "/finish"
	bob.do("POST", path, map[string]any{"outcome": "tech", "hours": 0, "rating": 8}, http.StatusBadRequest, nil)
	raw := bob.do("POST", path, map[string]any{
		"outcome": "completed", "hours": 2, "review": "Обзор", "rating": 10, "proof": "old-field-test",
	}, http.StatusOK, &player)
	if strings.Contains(raw, `"proof"`) || player.Turn.Playthrough.Rating == nil || *player.Turn.Playthrough.Rating != 10 {
		t.Fatalf("unexpected report = %s", raw)
	}
	alice.do("PATCH", event+"/playthroughs/"+itoa(player.Turn.Playthrough.ID), map[string]any{
		"hours": 2, "review": "Обзор", "proof": "old-field-edit-test",
	}, http.StatusNoContent, nil)
	if raw := alice.do("GET", event+"/export", nil, http.StatusOK, nil); strings.Contains(raw, "old-field-") {
		t.Fatal("ignored proof reached archive")
	}
	var queue []api.QueueEntry
	alice.do("GET", event+"/queue", nil, http.StatusOK, &queue)
	confirm := event + "/playthroughs/" + itoa(queue[0].ID) + "/confirm"
	revision := queue[0].Revision
	for _, req := range []map[string]any{
		{"revision": revision},
		{"revision": revision, "accept": nil},
		{"revision": revision, "accept": "false"},
		{"revision": revision, "accept": true, "pointsOverride": 0, "reason": "Причина\x00поправки"},
		{"revision": revision, "accept": false, "reason": "Причина\x00отклонения"},
	} {
		alice.do("POST", confirm, req, http.StatusBadRequest, nil)
	}
	alice.do("POST", event+"/grants", map[string]any{
		"requestId": "32ad7502-b100-4161-a472-9391f4bd547b", "targetUserId": ev.Members[1].UserID,
		"defId": "parachute", "reason": "Причина\x00выдачи",
	}, http.StatusBadRequest, nil)
	alice.do("GET", event+"/queue", nil, http.StatusOK, &queue)
	if len(queue) != 1 || queue[0].Playthrough.Hours != 2 || *queue[0].Playthrough.Rating != 10 ||
		len(queue[0].Playthrough.Effects) != 3 {
		t.Fatalf("invalid requests changed the pending report: %+v", queue)
	}
}
