package items_test

import (
	"slices"
	"testing"

	"github.com/eva-native/massive-bomj-roulette/server/internal/game"
)

func TestTechDropCarriesItemsToTheNextGame(t *testing.T) {
	sc := newScenario(t)
	a, b := sc.player("Алиса"), sc.player("Боб")
	sc.addGame("G1", 10, 80, 2015, a) // base 17
	sc.addGame("G2", 10, 80, 2015, b)
	sc.addGame("G3", 10, 80, 2015, b)
	sc.s.AddMovie(game.Movie{Title: "Шрек", AddedBy: b})
	sc.s.AddMovie(game.Movie{Title: "Матрица", AddedBy: b})

	spinItems(sc, a, "babina", "opaaa", "no_step_back")
	sc.spin(a, "G1")
	sc.spin(a, "Шрек")
	sc.watch(a, 8, "Отзыв")
	first := sc.playthrough(a)

	// Hours are optional: the game could not be played.
	sc.play(a, game.OutcomeTech, 0)
	sc.roundTrip()
	sc.expectTotal(a, 0)

	// Only the game wheel, and the broken game does not come back.
	sc.expectSteps(a, game.StepSpinGame, game.StepPlay)
	sc.expectWheel(a, "G2", "G3")
	sc.spin(a, "G2")
	// «Бабина» already spun its movie: no second movie spin.
	sc.expectSteps(a, game.StepPlay)

	second := sc.playthrough(a)
	for _, id := range []string{"babina", "opaaa", "no_step_back"} {
		it := sc.item(a, id)
		if !slices.Equal(it.Chain, []int64{second.ID}) || it.Placement != game.PlaceAttached {
			t.Errorf("%s: chain %v, placement %s; want only the new game %d", id, it.Chain, it.Placement, second.ID)
		}
		if slices.Contains(it.Chain, first.ID) {
			t.Errorf("%s still works on the broken game", id)
		}
	}

	sc.play(a, game.OutcomeCompleted, 10)
	sc.expectTotal(a, 17+rec+4) // «Зарплата» counts on the new game
	// The next turn is a normal one again.
	sc.expectSteps(a, game.StepSpinItems, game.StepSpinItems, game.StepSpinItems, game.StepSpinItems, game.StepSpinGame, game.StepPlay)
}

func TestTechDropDoesNotUseUpMultiGameItems(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	for _, g := range []string{"G1", "G2", "G3", "G4"} {
		sc.addGame(g, 10, 80, 2015, a)
	}
	spinItems(sc, a, "no_step_back", "ne_shturm", "ne_shturm")
	sc.spin(a, "G1")
	sc.play(a, game.OutcomeCompleted, 10)
	sc.clearItemSpins(a)
	sc.spin(a, "G2")
	sc.play(a, game.OutcomeTech, 0)
	_, err := sc.e.GrantItem(sc.s, sc.judge, a, "no_step_back")
	expectErr(t, err, game.ErrNotAllowed)
	sc.spin(a, "G3")

	// G2 does not count: the chain is G1, G3 and has room for one more.
	nsb := sc.item(a, "no_step_back")
	if len(nsb.Chain) != 2 {
		t.Fatalf("chain = %v, want 2 games", nsb.Chain)
	}
	sc.play(a, game.OutcomeCompleted, 10)
	if slices.Contains(sc.wheel(a), "no_step_back") {
		t.Fatal("technical drop prematurely ended the chain")
	}
	sc.clearItemSpins(a)
	sc.spin(a, "G4")
	sc.play(a, game.OutcomeCompleted, 10)
	sc.spin(a, "no_step_back")
}

func TestGrantedMovieReportKeepsItsOriginAfterTechDrop(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("G1", 10, 80, 2015, a)
	sc.addGame("G2", 10, 80, 2015, a)
	sc.clearItemSpins(a)
	item, err := sc.e.GrantItem(sc.s, sc.judge, a, "babina")
	if err != nil {
		t.Fatal(err)
	}
	sc.spin(a, "G1")
	step := sc.step(a)
	if step.Kind != game.StepSpinMovie {
		t.Fatalf("expected the movie wheel, got %s", step.Kind)
	}
	_, _, err = sc.e.Wheel(sc.s, a, step.ID)
	expectErr(t, err, game.ErrEmptyWheel)
	sc.s.AddMovie(game.Movie{Title: "Шрек", AddedBy: a})
	sc.spin(a, "Шрек")
	watchID, turnID := sc.step(a).ID, sc.s.CurrentTurn(a).ID
	sc.watch(a, 8, "Отзыв")
	sc.play(a, game.OutcomeTech, 0)
	sc.roundTrip()
	origin, watch := game.MovieReportStep(sc.s, sc.s.Item(item.ID))
	if origin == nil || watch == nil || origin.ID != turnID || watch.ID != watchID {
		t.Fatalf("lost manually granted movie report after tech. drop: %+v, %+v", origin, watch)
	}
	sc.spin(a, "G2")
	sc.expectSteps(a, game.StepPlay)
}

func TestRecordPointsAreAnEventSetting(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("G", 10, 80, 2015, a)
	two := 2
	sc.s.Settings.RecordPoints = &two

	spinItems(sc, a, "ne_shturm", "ne_shturm", "ne_shturm")
	sc.spin(a, "G")
	sc.play(a, game.OutcomeCompleted, 10)
	sc.expectTotal(a, 17+2)
}
