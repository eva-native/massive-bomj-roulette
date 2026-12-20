package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/eva-native/massive-bomj-roulette/server/internal/api"
)

func (s *Server) routePlay(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/events/{slug}/players/{userID}", s.getPlayer)
	mux.HandleFunc("POST /api/events/{slug}/steps/{id}/spin", s.spin)
	mux.HandleFunc("POST /api/events/{slug}/spins/{id}/acknowledge", s.acknowledgeSpin)
	mux.HandleFunc("POST /api/events/{slug}/steps/{id}/watch", s.watchMovie)
	mux.HandleFunc("POST /api/events/{slug}/steps/{id}/choose", s.choose)
	mux.HandleFunc("POST /api/events/{slug}/steps/{id}/finish", s.finish)
	mux.HandleFunc("POST /api/events/{slug}/items/{id}/use", s.useItem)
	mux.HandleFunc("POST /api/events/{slug}/items/{id}/input", s.itemInput)
	mux.HandleFunc("PATCH /api/events/{slug}/items/{id}/input", s.itemInput)
	mux.HandleFunc("POST /api/events/{slug}/items/{id}/confirm", s.confirmItem)
	mux.HandleFunc("POST /api/events/{slug}/playthroughs/{id}/confirm", s.confirmGame)
	mux.HandleFunc("PATCH /api/events/{slug}/playthroughs/{id}", s.editPlaythrough)
	mux.HandleFunc("PATCH /api/events/{slug}/playthroughs/{id}/review", s.editReview)
	mux.HandleFunc("POST /api/events/{slug}/players/{userID}/undo", s.undoStep)
	mux.HandleFunc("GET /api/events/{slug}/players/{userID}/playtime", s.playTime)
	mux.HandleFunc("POST /api/events/{slug}/players/{userID}/playtime", s.updatePlayTime)
	mux.HandleFunc("POST /api/events/{slug}/finish", s.finishEvent)
	mux.HandleFunc("GET /api/events/{slug}/export", s.exportEvent)
	mux.HandleFunc("GET /api/events/{slug}/leaderboard", s.leaderboard)
	mux.HandleFunc("GET /api/events/{slug}/queue", s.queue)
	mux.HandleFunc("GET /api/events/{slug}/activity", s.activity)
	mux.HandleFunc("GET /api/events/{slug}/activity/stats", s.activityStats)
	mux.HandleFunc("POST /api/events/{slug}/grants", s.grantItem)
	mux.HandleFunc("POST /api/events/{slug}/point-grants", s.grantPoints)
	mux.HandleFunc("GET /api/events/{slug}/stream", s.stream)
}

func (s *Server) acknowledgeSpin(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok || !requireLogin(w, r) {
		return
	}
	v, err := s.play.AcknowledgeSpin(r.Context(), r.PathValue("slug"), user(r), id)
	respond(s, w, http.StatusOK, v, err)
}

func (s *Server) watchMovie(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok || !requireLogin(w, r) {
		return
	}
	var req api.WatchMovieRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	v, err := s.play.WatchMovie(r.Context(), r.PathValue("slug"), user(r), id, req)
	respond(s, w, http.StatusOK, v, err)
}

func (s *Server) getPlayer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "userID")
	if !ok {
		return
	}
	v, err := s.play.Player(r.Context(), r.PathValue("slug"), user(r), id)
	respond(s, w, http.StatusOK, v, err)
}

// requireLogin writes 401 and returns false for anonymous requests.
func requireLogin(w http.ResponseWriter, r *http.Request) bool {
	if user(r) == nil {
		writeError(w, http.StatusUnauthorized, "нужно войти")
		return false
	}
	return true
}

func (s *Server) spin(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok || !requireLogin(w, r) {
		return
	}
	res, err := s.play.Spin(r.Context(), r.PathValue("slug"), user(r), id)
	respond(s, w, http.StatusOK, res, err)
}

func (s *Server) choose(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok || !requireLogin(w, r) {
		return
	}
	var req api.ChooseRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	v, err := s.play.Choose(r.Context(), r.PathValue("slug"), user(r), id, req.Choice)
	respond(s, w, http.StatusOK, v, err)
}

func (s *Server) finish(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok || !requireLogin(w, r) {
		return
	}
	// Older clients can still send proof; it can no longer modify the archive.
	var req struct {
		api.FinishRequest
		Proof json.RawMessage `json:"proof"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	v, err := s.play.Finish(r.Context(), r.PathValue("slug"), user(r), id, req.FinishRequest)
	respond(s, w, http.StatusOK, v, err)
}

func (s *Server) useItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok || !requireLogin(w, r) {
		return
	}
	v, err := s.play.Use(r.Context(), r.PathValue("slug"), user(r), id)
	respond(s, w, http.StatusOK, v, err)
}

func (s *Server) itemInput(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok || !requireLogin(w, r) {
		return
	}
	var req api.InputRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	set := s.play.Input
	if r.Method == http.MethodPatch {
		set = s.play.EditItemInput
	}
	if err := set(r.Context(), r.PathValue("slug"), user(r), id, req.Values); err != nil {
		s.serviceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) confirmItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok || !requireLogin(w, r) {
		return
	}
	var req api.ConfirmRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.play.ConfirmItem(r.Context(), r.PathValue("slug"), user(r), id, req.Accept, req.Reason); err != nil {
		s.serviceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) confirmGame(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok || !requireLogin(w, r) {
		return
	}
	var req struct {
		api.ConfirmPlaythroughRequest
		Accept *bool `json:"accept"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Accept == nil {
		writeError(w, http.StatusBadRequest, "укажите accept: true или false")
		return
	}
	req.ConfirmPlaythroughRequest.Accept = *req.Accept
	if err := s.play.ConfirmPlaythrough(r.Context(), r.PathValue("slug"), user(r), id, req.ConfirmPlaythroughRequest); err != nil {
		s.serviceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) editReview(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok || !requireLogin(w, r) {
		return
	}
	var req api.EditReviewRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.play.EditReview(r.Context(), r.PathValue("slug"), user(r), id, req); err != nil {
		s.serviceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) editPlaythrough(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok || !requireLogin(w, r) {
		return
	}
	var req struct {
		api.EditPlaythroughRequest
		Proof json.RawMessage `json:"proof"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.play.EditPlaythrough(r.Context(), r.PathValue("slug"), user(r), id, req.EditPlaythroughRequest); err != nil {
		s.serviceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) undoStep(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "userID")
	if !ok || !requireLogin(w, r) {
		return
	}
	if err := s.play.UndoStep(r.Context(), r.PathValue("slug"), user(r), id); err != nil {
		s.serviceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) finishEvent(w http.ResponseWriter, r *http.Request) {
	if !requireLogin(w, r) {
		return
	}
	if err := s.play.FinishEvent(r.Context(), r.PathValue("slug"), user(r)); err != nil {
		s.serviceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) exportEvent(w http.ResponseWriter, r *http.Request) {
	if !requireLogin(w, r) {
		return
	}
	slug := r.PathValue("slug")
	b, err := s.play.Export(r.Context(), slug, user(r))
	if err != nil {
		s.serviceError(w, err)
		return
	}
	name := fmt.Sprintf("mbr-%s-%s.json", slug, time.Now().Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(b)
}

func (s *Server) leaderboard(w http.ResponseWriter, r *http.Request) {
	rows, err := s.play.Leaderboard(r.Context(), r.PathValue("slug"), user(r))
	respond(s, w, http.StatusOK, rows, err)
}

func (s *Server) queue(w http.ResponseWriter, r *http.Request) {
	if !requireLogin(w, r) {
		return
	}
	q, err := s.play.Queue(r.Context(), r.PathValue("slug"), user(r))
	respond(s, w, http.StatusOK, q, err)
}

func (s *Server) activity(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	var before *int64
	if raw := r.URL.Query().Get("beforeId"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "beforeId должен быть положительным целым")
			return
		}
		before = &id
	}
	if limit > 200 {
		limit = 50
	}
	list, err := s.play.ActivityPage(r.Context(), r.PathValue("slug"), limit, before)
	respond(s, w, http.StatusOK, list, err)
}

func (s *Server) activityStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.play.ActivityStats(r.Context(), r.PathValue("slug"), r.URL.Query().Get("date"))
	respond(s, w, http.StatusOK, stats, err)
}

func (s *Server) grantItem(w http.ResponseWriter, r *http.Request) {
	if !requireLogin(w, r) {
		return
	}
	var req api.GrantItemRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	out, created, err := s.play.GrantItem(r.Context(), r.PathValue("slug"), user(r), req)
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	respond(s, w, status, out, err)
}

func (s *Server) grantPoints(w http.ResponseWriter, r *http.Request) {
	if !requireLogin(w, r) {
		return
	}
	var req api.GrantPointsRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	err := s.play.GrantPoints(r.Context(), r.PathValue("slug"), user(r), req)
	if err != nil {
		s.serviceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// keepAlive is how often an idle stream sends a comment, so proxies keep it open.
const keepAlive = 25 * time.Second

// stream sends server-sent events whenever the event changes. Clients
// refetch what they show; the message is only a hint.
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	eventID, err := s.play.EventID(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.serviceError(w, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	// send writes a frame; an error means the client is gone.
	send := func(format string, args ...any) bool {
		if _, err := fmt.Fprintf(w, format, args...); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !send("retry: 3000\n\n") {
		return
	}

	msgs, unsubscribe := s.live.Subscribe(eventID)
	defer unsubscribe()
	tick := time.NewTicker(keepAlive)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case m, ok := <-msgs:
			if !ok {
				return
			}
			b, _ := json.Marshal(m)
			if !send("event: change\ndata: %s\n\n", b) {
				return
			}
		case <-tick.C:
			if !send(": ping\n\n") {
				return
			}
		}
	}
}

func (s *Server) playTime(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "userID")
	if !ok {
		return
	}
	v, err := s.play.PlayTime(r.Context(), r.PathValue("slug"), user(r), id)
	respond(s, w, http.StatusOK, v, err)
}

func (s *Server) updatePlayTime(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "userID")
	if !ok || !requireLogin(w, r) {
		return
	}
	var req api.PlayTimeRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	v, err := s.play.UpdatePlayTime(r.Context(), r.PathValue("slug"), user(r), id, req)
	respond(s, w, http.StatusOK, v, err)
}
