package game

import (
	"fmt"
	"slices"
	"strings"
)

// CurrentStep skips unfinished steps belonging to suppressed items. Keeping
// the original steps lets a rewind restore them if it removes the blocker.
func (e *Engine) CurrentStep(s *State, t *Turn) *Step {
	return e.on(s).nextStep(t)
}

func (r *run) nextStep(t *Turn) *Step {
	if t == nil {
		return nil
	}
	for _, step := range t.Steps {
		if !step.Done && r.stepAvailable(t, step) {
			return step
		}
	}
	return nil
}

// StepAvailable reports whether an unfinished step should appear to players.
func (e *Engine) StepAvailable(s *State, t *Turn, st *Step) bool {
	return e.on(s).stepAvailable(t, st)
}

func (r *run) stepAvailable(t *Turn, st *Step) bool {
	it := r.s.Item(st.CreatedBy)
	if it == nil {
		return true
	}
	// Older Veteran rerolls were created by the very item they voided.
	if it.Placement == PlaceVoided {
		return st.Kind == StepSpinItems
	}
	return !r.blocked(it, r.turnItems(t)) &&
		(!r.def(it).BorrowsGamePool || r.gamePoolItem(t) == it)
}

// PendingReceipt only applies to live, unacknowledged rolls of the turn.
func (e *Engine) PendingReceipt(s *State, t *Turn) *Spin {
	if t != nil {
		for i := len(s.Spins) - 1; i >= 0; i-- {
			sp := s.Spins[i]
			if sp.TurnID == t.ID && !sp.Voided && sp.AwaitingReceipt {
				return sp
			}
		}
	}
	return nil
}

func (e *Engine) AcknowledgeSpin(s *State, actor PlayerID, spinID int64) error {
	sp := s.Spin(spinID)
	t := s.CurrentTurn(actor)
	if sp == nil || t == nil || sp.TurnID != t.ID || sp.Voided ||
		(sp.Wheel != WheelItems && sp.Wheel != WheelDrops) {
		return ErrWrongStep
	}
	sp.AwaitingReceipt = false
	return nil
}

const (
	DealApply   int64 = 1
	DealDecline int64 = 2
)

func (r *run) chooseDeal(t *Turn, st *Step, choice int64) error {
	switch choice {
	case DealApply:
		it := r.s.Item(st.CreatedBy)
		h, ok := r.def(it).Impl.(User)
		if !ok {
			return ErrNotAllowed
		}
		// Applying rewinds the game and removes this step. The item hook
		// remembers that the offer has been used when a new game is attached.
		return h.OnUse(r.ctx(it, t), &UseOps{r: r, turn: t, item: it}, r.self(it, 0))
	case DealDecline:
		st.Result = choice
		r.finishStep(st)
		r.stepDone(t, st)
		return nil
	default:
		return ErrBadInput
	}
}

// MovieForStep returns the saved film selection, including its original name
// if the catalogue entry was since removed.
func (e *Engine) MovieForStep(s *State, t *Turn, st *Step) Movie {
	for _, candidate := range t.Steps {
		if candidate == st {
			break
		}
		if candidate.Kind == StepSpinMovie && candidate.CreatedBy == st.CreatedBy && candidate.Done {
			if sp := s.Spin(candidate.SpinID); sp != nil && !sp.Voided {
				picked := sp.Picked()
				return Movie{ID: picked.ID, Title: picked.Label}
			}
		}
	}
	return Movie{}
}

func (e *Engine) WatchMovie(s *State, actor PlayerID, stepID int64, rating int, review string) error {
	if !s.IsParticipant(actor) {
		return ErrUnknownPlayer
	}
	review = strings.TrimSpace(review)
	if rating < 1 || rating > 10 || review == "" {
		return fmt.Errorf("%w: поставьте оценку от 1 до 10 и напишите отзыв о фильме", ErrBadInput)
	}
	r := e.on(s)
	for _, t := range s.Turns {
		if t.Player != actor {
			continue
		}
		_, st := t.step(stepID)
		if st == nil || st.Kind != StepWatchMovie {
			continue
		}
		it := s.Item(st.CreatedBy)
		if r.blocked(it, r.turnItems(t)) {
			return ErrNotAllowed
		}
		if st.Done {
			if !it.Rejected || it.MovieReport == nil {
				return ErrWrongStep
			}
		} else if _, _, err := r.currentStep(actor, stepID); err != nil {
			return err
		}
		movie := e.MovieForStep(s, t, st)
		if movie.ID == 0 {
			return ErrNotAllowed
		}
		it.MovieReport = &MovieReport{Movie: movie.ID, Title: movie.Title, Rating: rating, Review: review}
		it.Input = map[string]any{"watched": true}
		it.Submitted, it.Confirmed, it.Rejected, it.RejectReason = true, false, false, ""
		if !st.Done {
			r.finishStep(st)
		}
		return nil
	}
	return ErrWrongStep
}

// MovieReportStep also finds reports carried from an earlier technical drop.
func MovieReportStep(s *State, it *Item) *Step {
	turnID := it.TurnID
	if sp := s.Spin(it.SpinID); sp != nil {
		turnID = sp.TurnID
	}
	t := s.Turn(turnID)
	if t != nil {
		i := slices.IndexFunc(t.Steps, func(st *Step) bool {
			return st.CreatedBy == it.ID && st.Kind == StepWatchMovie
		})
		if i >= 0 {
			return t.Steps[i]
		}
	}
	return nil
}
