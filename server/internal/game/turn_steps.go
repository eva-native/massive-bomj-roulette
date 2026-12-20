package game

import (
	"fmt"
	"slices"
	"strings"
)

// CurrentStep skips empty item wheels and steps belonging to suppressed items.
// Keeping the latter lets a rewind restore them if it removes the blocker.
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
	if st.Skipped || r.emptyItemStep(t, st) {
		return false
	}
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

func (r *run) emptyItemStep(t *Turn, st *Step) bool {
	switch st.Kind {
	case StepSpinItems:
		return len(r.itemChoices(t, WheelItems)) == 0
	case StepSpinDrop:
		return len(r.itemChoices(t, WheelDrops)) == 0
	case StepChooseItem:
		return len(r.e.ItemOptions(r.s, t, st)) == 0
	}
	return false
}

// SkipEmptyItemSteps commits empty steps passed on the way to the current
// step, so a later settings change can't put them back in front of the player.
func (e *Engine) SkipEmptyItemSteps(s *State, t *Turn) bool {
	if t == nil || e.PendingReceipt(s, t) != nil {
		return false
	}
	r := e.on(s)
	current := r.nextStep(t)
	changed := false
	for _, st := range t.Steps {
		if st == current {
			break
		}
		if !st.Done && !st.Skipped && r.emptyItemStep(t, st) {
			st.Skipped = true
			changed = true
		}
	}
	return changed
}

// A forced game choice is only available while the effect that activated its
// bonus works. Undoing a later blocker exposes the original choice again.
func (r *run) forcedGameChoiceSuppressed(t *Turn, st *Step) bool {
	bonusID := st.ForcedGameChoiceBy
	if bonusID != 0 {
		if bonus := r.s.Item(bonusID); bonus == nil || bonus.Placement == PlaceVoided {
			return true
		}
	} else {
		// Old saved choices have no link. Only infer it for a base step
		// with exactly one spent game-choice bonus, which was forced.
		if st.CreatedBy != 0 {
			return false
		}
		for _, it := range r.s.Items {
			if it.TurnID != t.ID || it.Placement != PlaceUsed || r.def(it).Use != UseInsteadOfGameSpin {
				continue
			}
			if bonusID != 0 || !it.Forced {
				return false
			}
			bonusID = it.ID
		}
	}
	if bonusID != 0 {
		group := r.turnItems(t)
		for _, it := range r.s.Items {
			if it.Player == t.Player && it.FinishedBy == bonusID && r.blocked(it, group) {
				return true
			}
		}
	}
	return false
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

// MovieReportStep finds the original turn and step even after the item moves
// to another turn on a technical drop.
func MovieReportStep(s *State, it *Item) (*Turn, *Step) {
	if sp := s.Spin(it.SpinID); sp != nil {
		return watchStepInTurn(s.Turn(sp.TurnID), it.ID)
	}
	turn, step := watchStepInTurn(s.Turn(it.TurnID), it.ID)
	if step != nil || it.MovieReport == nil {
		return turn, step
	}
	// A grant has no spin to identify its original turn after a technical drop.
	for _, t := range s.Turns {
		if t.Player == it.Player && t.ID != it.TurnID {
			if turn, st := watchStepInTurn(t, it.ID); st != nil {
				return turn, st
			}
		}
	}
	return nil, nil
}

func watchStepInTurn(t *Turn, itemID int64) (*Turn, *Step) {
	if t != nil {
		i := slices.IndexFunc(t.Steps, func(st *Step) bool {
			return st.CreatedBy == itemID && st.Kind == StepWatchMovie
		})
		if i >= 0 {
			return t, t.Steps[i]
		}
	}
	return nil, nil
}
