package game

import (
	"fmt"
	"slices"
)

// rewindTo undoes a done step and everything that happened because of it, so
// the step can be taken again:
//
//   - steps added by hooks after the step was done are removed;
//   - spins of the step and of removed steps are voided, and so are the items
//     they produced;
//   - a playthrough created after the step is deleted, and its items wait
//     for the next game again.
//
// It fails if a step that existed before (for example "play") is already done.
func (r *run) rewindTo(t *Turn, anchor *Step) error {
	i, _ := t.step(anchor.ID)
	if i < 0 || !anchor.Done {
		return fmt.Errorf("%w: шаг ещё не сделан", ErrNotAllowed)
	}
	since := anchor.DoneSeq

	removed := map[int64]bool{}
	for _, st := range t.Steps[i+1:] {
		switch {
		case st.CreatedSeq > since && !st.FromGrant:
			removed[st.ID] = true
		case st.Done:
			return ErrTooLate
		}
	}

	undo := map[int64]bool{anchor.ID: true}
	for id := range removed {
		undo[id] = true
	}
	for _, sp := range r.s.Spins {
		if sp.TurnID == t.ID && undo[sp.StepID] && !sp.Voided {
			sp.Voided = true
			for _, it := range r.s.Items {
				if it.SpinID == sp.ID && it.Placement != PlaceVoided {
					r.voidItem(it)
				}
			}
		}
	}

	if pt := r.s.Playthrough(t.Playthrough); pt != nil && pt.Seq > since {
		r.deletePlaythrough(t, pt)
	}

	for _, st := range t.Steps {
		if undo[st.ID] && st.Kind == StepWatchMovie {
			it := r.s.Item(st.CreatedBy)
			it.MovieReport, it.Input = nil, nil
			it.Submitted, it.Confirmed, it.Rejected, it.RejectReason = false, false, false, ""
		}
		st.GameFilters = slices.DeleteFunc(st.GameFilters, func(filter GameFilter) bool {
			return r.s.Item(filter.Item).Placement == PlaceVoided
		})
		if st.ChoiceBy == 0 {
			continue
		}
		token := r.s.Item(st.ChoiceBy)
		if token.Placement == PlaceVoided {
			st.Kind = StepSpinItems
			if st.ChoiceWheel == WheelDrops {
				st.Kind = StepSpinDrop
			}
			st.ChoiceBy, st.ChoiceWheel, st.ItemChoices = 0, "", nil
		} else if removed[st.ID] {
			token.Placement = PlacePocket
		}
	}
	t.Steps = slices.DeleteFunc(t.Steps, func(st *Step) bool { return removed[st.ID] })
	if anchor.Kind == StepChooseDeal && anchor.Result == DealDecline {
		r.s.Item(anchor.CreatedBy).State = nil
	}
	anchor.Done, anchor.DoneSeq, anchor.Result, anchor.SpinID = false, 0, 0, 0

	t.Game = 0
	var lastSeq int64
	for _, step := range t.Steps {
		if step.Done && step.DoneSeq > lastSeq && (step.Kind == StepSpinGame || step.Kind == StepChooseGame) {
			t.Game = step.Result
			lastSeq = step.DoneSeq
		}
	}
	return nil
}

func (r *run) deletePlaythrough(t *Turn, pt *Playthrough) {
	r.s.Playthroughs = slices.DeleteFunc(r.s.Playthroughs, func(p *Playthrough) bool { return p == pt })
	t.Playthrough = 0
	for _, it := range r.s.Items {
		if !slices.Contains(it.Chain, pt.ID) {
			continue
		}
		it.Chain = slices.DeleteFunc(it.Chain, func(id int64) bool { return id == pt.ID })
		if len(it.Chain) > 0 || it.Placement != PlaceAttached {
			continue
		}
		if r.def(it).Kind == KindBonus && !it.Forced {
			it.Placement = PlacePocket // a bonus spent on this game goes back
		} else {
			it.Placement = PlacePending
		}
	}
}
