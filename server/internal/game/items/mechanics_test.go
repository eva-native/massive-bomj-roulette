package items_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/eva-native/massive-bomj-roulette/server/internal/game"
)

func TestBabina(t *testing.T) {
	sc := newScenario(t)
	a, b := sc.player("Алиса"), sc.player("Боб")
	sc.addGame("G1", 10, 80, 2015, a) // base 17
	sc.addGame("G2", 10, 80, 2015, a)
	m1 := sc.s.AddMovie(game.Movie{Title: "Шрек", AddedBy: b})
	sc.s.AddMovie(game.Movie{Title: "Матрица", AddedBy: b})

	spinItems(sc, a, "babina", "ne_shturm", "ne_shturm")
	sc.spin(a, "G1")
	sc.expectSteps(a, game.StepSpinMovie, game.StepWatchMovie, game.StepPlay)
	sc.spin(a, "Шрек")
	sc.roundTrip()

	bab := sc.item(a, "babina")
	var st struct{ Movie int64 }
	if err := json.Unmarshal(bab.State, &st); err != nil || st.Movie != m1.ID {
		t.Fatalf("babina state = %s, want movie %d", bab.State, m1.ID)
	}

	// Only the owner may submit a valid movie report; the old checkbox can't bypass it.
	expectErr(t, sc.e.SetInput(sc.s, b, bab.ID, map[string]any{"watched": true}), game.ErrNotAllowed)
	expectErr(t, sc.e.SetInput(sc.s, a, bab.ID, map[string]any{"watched": true}), game.ErrNotAllowed)
	expectErr(t, sc.e.WatchMovie(sc.s, a, sc.step(a).ID, 0, "Отзыв"), game.ErrBadInput)
	expectErr(t, sc.e.WatchMovie(sc.s, a, sc.step(a).ID, 8, "  "), game.ErrBadInput)
	sc.watch(a, 8, "Отзыв")

	sc.play(a, game.OutcomeCompleted, 10)
	sc.expectTotal(a, 17+rec) // +10 waits for the judge
	if err := sc.e.ConfirmItem(sc.s, sc.judge, bab.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	sc.expectTotal(a, 17+rec+10)

	// A watched movie never comes up again for Alice.
	sc.spin(a, "babina")
	sc.clearItemSpins(a)
	sc.spin(a, "G2")
	sc.expectWheel(a, "Матрица")
}

func TestGeraltKeepsTheLongerGame(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("Short", 5, 80, 2015, a)
	sc.addGame("Long", 40, 80, 2015, a)
	sc.addGame("Mid", 20, 80, 2015, sc.judge)

	spinItems(sc, a, "geralt", "ne_shturm", "ne_shturm")
	sc.expectWheel(a, "Short", "Long")
	sc.spin(a, "Long")
	sc.expectSteps(a, game.StepSpinGame, game.StepPlay)
	sc.expectWheel(a, "Short", "Mid") // the second spin cannot repeat the first game
	sc.spin(a, "Short")
	sc.expectSteps(a, game.StepPlay)
	if got := sc.currentGame(a); got != "Long" {
		t.Fatalf("game = %q, want Long", got)
	}
}

func TestGeraltTieLetsThePlayerChoose(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	e1 := sc.addGame("Equal 1", 10, 80, 2015, a)
	sc.addGame("Equal 2", 10, 80, 2015, a)

	spinItems(sc, a, "geralt", "ne_shturm", "ne_shturm")
	sc.spin(a, "Equal 2")
	sc.spin(a, "Equal 1")
	sc.expectSteps(a, game.StepChooseGame, game.StepPlay)
	if err := sc.e.Choose(sc.s, a, sc.step(a).ID, 9999); err == nil {
		t.Fatal("a game outside the options must be rejected")
	}
	sc.choose(a, e1.ID)
	if got := sc.currentGame(a); got != "Equal 1" {
		t.Fatalf("game = %q, want Equal 1", got)
	}
}

func TestDropWheelIncludesVeteranWithoutReroll(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("First", 10, 80, 2015, a)
	sc.addGame("Equal 1", 10, 80, 2015, a)
	sc.addGame("Equal 2", 10, 80, 2015, a)

	spinItems(sc, a, "ne_shturm", "ne_shturm", "ne_shturm")
	sc.spin(a, "First")
	sc.play(a, game.OutcomeDropped, 1)

	// The drop wheel has only drop debuffs.
	cat := sc.e.Catalog()
	for _, id := range sc.wheel(a) {
		if cat.Def(id).Kind != game.KindDrop {
			t.Fatalf("%s is on the drop wheel", id)
		}
	}
	sc.spin(a, "veteran")
	sc.spin(a, "Equal 1")
	expectErr(t, sc.use(a, "veteran"), game.ErrNotAllowed)
	sc.expectSteps(a, game.StepPlay)
}

func TestBorrowGame(t *testing.T) {
	sc := newScenario(t)
	a, b := sc.player("Алиса"), sc.player("Боб")
	sc.addGame("A1", 10, 80, 2015, a)
	sc.addGame("B1", 10, 80, 2015, b)
	sc.addGame("B2", 10, 80, 2015, b)

	sc.spin(a, "borrow_game")
	sc.expectSteps(a, game.StepSpinItems, game.StepSpinItems, game.StepChoosePlayer, game.StepSpinGame, game.StepPlay)
	spinItems(sc, a, "ne_shturm", "ne_shturm")

	if err := sc.e.Choose(sc.s, a, sc.step(a).ID, int64(a)); err == nil {
		t.Fatal("choosing yourself must fail")
	}
	sc.choose(a, int64(b))
	sc.roundTrip()
	sc.expectWheel(a, "B1", "B2")
	sc.spin(a, "B2")
	if got := sc.currentGame(a); got != "B2" {
		t.Fatalf("game = %q, want B2", got)
	}
	sc.play(a, game.OutcomeCompleted, 10)
	sc.clearItemSpins(a)
	sc.expectWheel(a, "A1", "B1")
}

func TestNoStepBackThreeCompletions(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("G1", 10, 80, 2015, a) // 10 + 3 + 4 = 17
	sc.addGame("G2", 20, 70, 2010, a) // 20 + 5 + 4 = 29
	sc.addGame("G3", 30, 90, 2024, a) // 30 + 1 + 1 = 32
	sc.addGame("G4", 10, 80, 2015, a)

	spinItems(sc, a, "no_step_back", "ne_shturm", "ne_shturm")
	sc.spin(a, "G1")
	sc.play(a, game.OutcomeCompleted, 10)
	for _, g := range []string{"G2", "G3"} {
		sc.roundTrip()
		if slices.Contains(sc.wheel(a), "no_step_back") {
			t.Fatalf("chain still active before %s", g)
		}
		sc.clearItemSpins(a)
		sc.spin(a, g)
		sc.play(a, game.OutcomeCompleted, float64(sc.game(g).HLTB))
	}
	// 3 completions with a record each, plus 30% of 17+29+32=78 → 23.
	sc.expectTotal(a, 17+rec+29+rec+32+rec+23)

	first := sc.item(a, "no_step_back")
	sc.spin(a, "no_step_back")
	sc.clearItemSpins(a)
	sc.spin(a, "G4")
	if n := len(first.Chain); n != 3 {
		t.Fatalf("chain has %d games, want 3 (the 4th game is outside)", n)
	}
	if got := sc.item(a, "no_step_back").Chain; !slices.Equal(got, []int64{sc.playthrough(a).ID}) {
		t.Fatalf("second chain = %v, want only G4", got)
	}
}

func TestNoStepBackDropEndsTheChain(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("G1", 10, 80, 2015, a) // 17
	sc.addGame("G2", 20, 70, 2010, a) // 29
	sc.addGame("G3", 10, 80, 2015, a)

	spinItems(sc, a, "no_step_back", "ne_shturm", "ne_shturm")
	sc.spin(a, "G1")
	sc.play(a, game.OutcomeCompleted, 10)
	sc.clearItemSpins(a)
	sc.spin(a, "G2")
	sc.play(a, game.OutcomeDropped, 5)
	sc.expectTotal(a, 17+rec-29) // −100% instead of −50%

	first := sc.item(a, "no_step_back")
	if _, err := sc.e.GrantItem(sc.s, sc.judge, a, "no_step_back"); err != nil {
		t.Fatalf("the confirmed drop ended the old chain: %v", err)
	}
	sc.spin(a, "self_sufficient")
	sc.spin(a, "G3")
	if n := len(first.Chain); n != 2 {
		t.Fatalf("chain has %d games, want 2 (the drop ended it)", n)
	}
}

func TestNoStepBackUnavailableBeforeAttachment(t *testing.T) {
	sc := newScenario(t)
	a, b := sc.player("Алиса"), sc.player("Боб")
	sc.spin(a, "pick_item")
	sc.spin(a, "no_step_back")
	if slices.Contains(sc.wheel(a), "no_step_back") || !slices.Contains(sc.wheel(b), "no_step_back") {
		t.Fatal("wheel did not exclude the pending effect only for its owner")
	}
	sc.mustUse(a, "pick_item")
	st := sc.step(a)
	option := int64(slices.Index(st.ItemChoices, "no_step_back") + 1)
	if _, ok := sc.e.ItemOptions(sc.s, sc.s.CurrentTurn(a), st)[option]; ok {
		t.Fatal("pending effect offered for manual choice")
	}
	expectErr(t, sc.e.Choose(sc.s, a, st.ID, option), game.ErrNotAllowed)
	_, err := sc.e.GrantItem(sc.s, sc.judge, a, "no_step_back")
	expectErr(t, err, game.ErrNotAllowed)
	if _, err := sc.e.UndoLastStep(sc.s, sc.judge, a); err != nil {
		t.Fatal(err)
	}
	sc.roundTrip()
	sc.spin(a, "no_step_back") // the cancelled roll does not count
}

func TestParachuteCancelsNoStepBackPenalty(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("G1", 10, 80, 2015, a) // 17
	sc.addGame("G2", 20, 70, 2010, a) // 29

	spinItems(sc, a, "no_step_back", "ne_shturm", "ne_shturm")
	sc.spin(a, "G1")
	sc.play(a, game.OutcomeCompleted, 10)
	sc.spin(a, "parachute") // goes to the pocket
	if sc.item(a, "parachute").Placement != game.PlacePocket {
		t.Fatal("a rolled bonus belongs in the pocket")
	}
	sc.clearItemSpins(a)
	sc.spin(a, "G2")
	sc.mustUse(a, "parachute")
	sc.play(a, game.OutcomeDropped, 5)
	sc.expectTotal(a, 17+rec) // the drop costs nothing
}

func TestPutinVoteForcesTheNextBonus(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("G1", 20, 70, 2010, a) // 29

	spinItems(sc, a, "putin_vote", "parachute", "parachute")
	putin := sc.item(a, "putin_vote")
	var first, second *game.Item
	for _, it := range sc.s.Items {
		if it.Player == a && it.DefID == "parachute" {
			if first == nil {
				first = it
			} else {
				second = it
			}
		}
	}
	if !putin.Finished || !first.Forced || first.Placement != game.PlacePending {
		t.Fatalf("first parachute should be forced onto the next game: putin finished=%v, parachute %+v", putin.Finished, first)
	}
	if second.Placement != game.PlacePocket {
		t.Fatalf("second parachute placement = %s, want pocket", second.Placement)
	}

	sc.spin(a, "G1")
	sc.play(a, game.OutcomeDropped, 2)
	sc.expectTotal(a, 0) // the forced parachute saved the drop
}

func TestDevilDealRerollsTheGameAndResetsTheWheel(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("Old", 10, 80, 2015, a)
	sc.addGame("New", 10, 80, 2015, a)

	spinItems(sc, a, "ne_shturm", "ne_shturm", "ne_shturm")
	sc.spin(a, "Old")
	sc.play(a, game.OutcomeCompleted, 10)

	sc.spin(a, "devil_deal")
	if err := sc.use(a, "devil_deal"); err == nil {
		t.Fatal("nothing to reroll before the game is spun")
	}
	sc.clearItemSpins(a)
	sc.expectWheel(a, "New")
	sc.spin(a, "New")
	ptBefore := sc.playthrough(a).ID

	sc.choose(a, game.DealApply)
	sc.expectSteps(a, game.StepSpinGame, game.StepPlay)
	if sc.s.Playthrough(ptBefore) != nil {
		t.Fatal("the old playthrough must be gone")
	}
	sc.expectWheel(a, "Old", "New") // finished games are back
	sc.spin(a, "Old")
	if sc.item(a, "devil_deal").Placement != game.PlaceAttached {
		t.Fatal("the deal keeps working on the new game")
	}
	sc.expectSteps(a, game.StepPlay) // The same deal does not ask again.
}

func TestDevilDealRerollsPrivateSpinInsteadOfForcedChoice(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("Средняя игра", 15, 80, 2015, a)
	sc.addGame("Обычная игра", 10, 80, 2015, a)
	sc.s.AddGame(game.Game{Title: "Первая игра из Преисподней", SpecialKey: "smuta"})
	sc.s.AddGame(game.Game{Title: "Вторая игра из Преисподней", SpecialKey: "smuta"})

	startGame(sc, a, "Средняя игра")
	sc.play(a, game.OutcomeCompleted, 15)
	spinItems(sc, a, "putin_vote", "lucky_wheel", "smuta", "devil_deal")
	step := sc.step(a)
	if step.Kind != game.StepChooseGame || sc.e.StepKind(sc.s, sc.s.CurrentTurn(a), step) != game.StepSpinGame {
		t.Fatalf("private spin did not replace the forced choice: %+v", step)
	}
	sc.spin(a, "Первая игра из Преисподней")
	stepID, spinID, playthroughID := step.ID, step.SpinID, sc.playthrough(a).ID
	sc.roundTrip()

	sc.choose(a, game.DealApply)
	turn := sc.s.CurrentTurn(a)
	step = sc.step(a)
	if step.ID != stepID || step.Kind != game.StepChooseGame || step.SpinID != 0 ||
		sc.e.StepKind(sc.s, turn, step) != game.StepSpinGame {
		t.Fatalf("rewound private spin = %+v", step)
	}
	if !sc.s.Spin(spinID).Voided || sc.s.Playthrough(playthroughID) != nil {
		t.Fatal("the old spin and playthrough must be undone")
	}
	sc.expectWheel(a, "Первая игра из Преисподней", "Вторая игра из Преисподней")
	sc.spin(a, "Вторая игра из Преисподней")
	if got := sc.currentGame(a); got != "Вторая игра из Преисподней" {
		t.Fatalf("game after reroll = %q", got)
	}
}

func TestRerollUndoesTheLastSpin(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("G1", 10, 80, 2015, a)
	sc.addGame("G2", 10, 80, 2015, a)

	sc.spin(a, "reroll")
	sc.spin(a, "opaaa")
	sc.mustUse(a, "reroll")
	if sc.item(a, "reroll").Placement != game.PlaceUsed {
		t.Fatal("the reroll is spent")
	}
	for _, it := range sc.s.Items {
		if it.DefID == "opaaa" && it.Placement != game.PlaceVoided {
			t.Fatal("the rerolled item must be voided")
		}
	}
	sc.expectSteps(a, game.StepSpinItems, game.StepSpinItems, game.StepSpinGame, game.StepPlay)

	sc.spin(a, "reroll") // a second reroll, for the game spin
	sc.clearItemSpins(a)
	sc.addGame("Other", 10, 80, 2015, sc.judge)
	sc.spin(a, "G1")
	sc.mustUse(a, "reroll")
	sc.expectWheel(a, "G1", "G2")
	sc.expectSteps(a, game.StepSpinGame, game.StepPlay)
	if sc.s.CurrentTurn(a).Playthrough != 0 {
		t.Fatal("rerolling the game spin removes the playthrough")
	}
	sc.spin(a, "G2")
	if got := sc.currentGame(a); got != "G2" {
		t.Fatalf("game = %q, want G2", got)
	}
}

func TestRerollOnlyRightAfterASpin(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("G1", 10, 80, 2015, a)

	spinItems(sc, a, "reroll", "ne_shturm", "ne_shturm")
	sc.spin(a, "G1")
	sc.finish(a, game.OutcomeCompleted, 10)
	expectErr(t, sc.use(a, "reroll"), game.ErrNotAllowed)
}

func TestPlotArmorBlocksEffects(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("G1", 10, 80, 2015, a) // 17
	sc.addGame("G2", 30, 80, 2015, a)

	spinItems(sc, a, "geralt", "plot_armor", "opaaa")
	sc.spin(a, "G1")
	sc.expectSteps(a, game.StepPlay) // geralt is blocked: no second spin
	sc.play(a, game.OutcomeCompleted, 10)
	sc.expectTotal(a, 17+rec) // opaaa is blocked too
}

func TestSelfSufficientBlocksBonuses(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("G1", 10, 80, 2015, a)
	sc.addGame("G2", 10, 80, 2015, a)

	spinItems(sc, a, "ne_shturm", "parachute", "ne_shturm")
	sc.spin(a, "G1")
	sc.play(a, game.OutcomeDropped, 1)
	sc.spin(a, "self_sufficient")
	sc.spin(a, "G2")
	expectErr(t, sc.use(a, "parachute"), game.ErrNotAllowed)
	if sc.item(a, "parachute").Placement != game.PlacePocket {
		t.Fatal("the bonus stays in the pocket")
	}
}

func TestLuckyWheelChoosesTheGame(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("G1", 10, 80, 2015, a)
	g2 := sc.addGame("G2", 10, 80, 2015, a)

	spinItems(sc, a, "lucky_wheel", "ne_shturm")
	expectErr(t, sc.use(a, "lucky_wheel"), game.ErrNotAllowed) // only instead of the game spin
	sc.clearItemSpins(a)
	sc.mustUse(a, "lucky_wheel")
	sc.expectSteps(a, game.StepChooseGame, game.StepPlay)
	sc.choose(a, g2.ID)
	if got := sc.currentGame(a); got != "G2" {
		t.Fatalf("game = %q, want G2", got)
	}
}

func TestDealPrecedesBabinaAndMustBeDecided(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("G1", 10, 80, 2015, a)
	sc.s.AddMovie(game.Movie{Title: "Шрек"})
	spinItems(sc, a, "devil_deal", "babina", "ne_shturm")
	sc.spin(a, "G1")
	sc.expectSteps(a, game.StepChooseDeal, game.StepSpinMovie, game.StepWatchMovie, game.StepPlay)
	expectErr(t, sc.e.FinishGame(sc.s, a, sc.step(a).ID, game.OutcomeCompleted, 10), game.ErrWrongStep)
	sc.choose(a, game.DealDecline)
	if _, err := sc.e.UndoLastStep(sc.s, sc.judge, a); err != nil {
		t.Fatal(err)
	}
	sc.expectSteps(a, game.StepChooseDeal, game.StepSpinMovie, game.StepWatchMovie, game.StepPlay)
	sc.choose(a, game.DealDecline)
	sc.spin(a, "Шрек")
	sc.watch(a, 10, "Замечательный фильм")
	sc.expectSteps(a, game.StepPlay)
}

func TestPutinVoteBurnsAForcedReroll(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("G1", 10, 80, 2015, a)

	spinItems(sc, a, "putin_vote", "reroll", "ne_shturm")
	rr := sc.item(a, "reroll")
	if rr.Placement != game.PlaceUsed || len(rr.Chain) != 0 {
		t.Fatalf("a forced reroll must burn: %+v", rr)
	}
	sc.spin(a, "G1")
	for _, it := range sc.s.Items {
		if it.DefID == "reroll" && len(it.Chain) > 0 {
			t.Fatal("the burnt reroll must not sit on the game")
		}
	}
}

func TestPutinVoteForcesLuckyWheel(t *testing.T) {
	sc := newScenario(t)
	a := sc.player("Алиса")
	sc.addGame("G1", 10, 80, 2015, a)
	g2 := sc.addGame("G2", 10, 80, 2015, a)

	spinItems(sc, a, "putin_vote", "lucky_wheel", "devil_deal")
	sc.expectSteps(a, game.StepChooseGame, game.StepPlay) // the game spin became a choice
	sc.choose(a, g2.ID)
	if got := sc.currentGame(a); got != "G2" {
		t.Fatalf("game = %q, want G2", got)
	}
	sc.choose(a, game.DealApply)
	sc.expectSteps(a, game.StepSpinGame, game.StepPlay)
	sc.spin(a, "G2")
	sc.expectSteps(a, game.StepPlay)
}

func TestFirstGamePoolEffectWins(t *testing.T) {
	for _, tt := range []struct {
		first, second string
		want          string
	}{
		{"borrow_game", "smuta", "Игра друга"},
		{"borrow_game", "zemsky_sobor", "Игра друга"},
		{"zemsky_sobor", "smuta", "Чистилище"},
		{"smuta", "zemsky_sobor", "Преисподняя"},
	} {
		t.Run(tt.first+"_before_"+tt.second, func(t *testing.T) {
			sc := newScenario(t)
			a, b := sc.player("Алиса"), sc.player("Боб")
			sc.addGame("Своя игра", 10, 80, 2015, a)
			sc.addGame("Игра друга", 10, 80, 2015, b)
			sc.s.AddGame(game.Game{Title: "Преисподняя", SpecialKey: "smuta"})
			sc.s.AddGame(game.Game{Title: "Чистилище", SpecialKey: "zemsky_sobor"})
			sc.spin(a, tt.first)
			if slices.Contains(sc.wheel(a), "borrow_game") != (tt.first == "borrow_game") {
				t.Fatal("availability of «Чужая игра» contradicts the first result")
			}
			sc.spin(a, tt.second)
			if slices.Contains(sc.wheel(a), "borrow_game") {
				t.Fatal("the third spin still offers «Чужая игра» after a closed pool")
			}
			sc.spin(a, "ne_shturm")
			if tt.first == "borrow_game" {
				sc.choose(a, int64(b))
			} else {
				sc.expectSteps(a, game.StepSpinGame, game.StepPlay)
			}
			sc.expectWheel(a, tt.want)
		})
	}
}

func TestClosedPoolAlsoExcludesBorrowFromManualItemChoice(t *testing.T) {
	for _, private := range []string{"smuta", "zemsky_sobor"} {
		t.Run(private, func(t *testing.T) {
			sc := newScenario(t)
			a, b := sc.player("Алиса"), sc.player("Боб")
			sc.addGame("Своя игра", 10, 80, 2015, a)
			sc.addGame("Игра друга", 10, 80, 2015, b)

			startGame(sc, a, "Своя игра", "pick_item")
			sc.play(a, game.OutcomeCompleted, 10)
			spinItems(sc, a, "borrow_game", private)
			sc.mustUse(a, "pick_item")
			turn, choice := sc.s.CurrentTurn(a), sc.step(a)
			options := sc.e.ItemOptions(sc.s, turn, choice)
			borrow := int64(slices.Index(choice.ItemChoices, "borrow_game") + 1)
			if _, available := options[borrow]; available || borrow == 0 {
				t.Fatal("expected «Чужая игра» to be filtered from the prepared choices")
			}
			expectErr(t, sc.e.Choose(sc.s, a, choice.ID, borrow), game.ErrNotAllowed)
			sc.choose(a, int64(slices.Index(choice.ItemChoices, "ne_shturm")+1))
			sc.clearItemSpins(a)
			sc.choose(a, int64(b))
			sc.expectWheel(a, "Игра друга")
		})
	}
}

func TestPlotArmorRestoresGameSpinAfterForcedLuckyWheel(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		name := "with bonus reference"
		if legacy {
			name = "older saved turn"
		}
		t.Run(name, func(t *testing.T) {
			sc := newScenario(t)
			a := sc.player("Алиса")
			g1 := sc.addGame("G1", 10, 80, 2015, a)
			sc.spin(a, "putin_vote")
			sc.spin(a, "lucky_wheel")
			if sc.item(a, "lucky_wheel").Placement != game.PlaceUsed {
				t.Fatal("«Колесо удачи» was not forced")
			}
			if legacy {
				for _, step := range sc.s.CurrentTurn(a).Steps {
					step.ForcedGameChoiceBy = 0
				}
			}
			sc.spin(a, "plot_armor")
			sc.roundTrip()
			// A regular spin is rebuilt from the eligible pool, without the
			// options saved before the game-choice bonus was blocked.
			sc.addGame("G2", 10, 80, 2015, a)
			turn, step := sc.s.CurrentTurn(a), sc.step(a)
			if kind := sc.e.StepKind(sc.s, turn, step); kind != game.StepSpinGame {
				t.Fatalf("blocked choice step = %s, want spin_game", kind)
			}
			expectErr(t, sc.e.Choose(sc.s, a, step.ID, g1.ID), game.ErrWrongStep)
			sc.expectWheel(a, "G1", "G2")
			if _, err := sc.e.UndoLastStep(sc.s, sc.judge, a); err != nil {
				t.Fatal(err)
			}
			sc.spin(a, "ne_shturm")
			if kind := sc.e.StepKind(sc.s, turn, sc.step(a)); kind != game.StepChooseGame {
				t.Fatalf("step after undo = %s, want choose_game", kind)
			}
			sc.choose(a, g1.ID)
			sc.expectSteps(a, game.StepPlay)
		})
	}
}

func TestPlotArmorSkipsBorrowChoiceInEitherOrder(t *testing.T) {
	for _, order := range [][]string{{"borrow_game", "plot_armor"}, {"plot_armor", "borrow_game"}} {
		t.Run(order[0], func(t *testing.T) {
			sc := newScenario(t)
			a := sc.player("Алиса")
			sc.addGame("Своя игра", 10, 80, 2015, a)
			spinItems(sc, a, "ne_shturm", order[0], order[1])
			sc.expectSteps(a, game.StepSpinGame, game.StepPlay)
			sc.expectWheel(a, "Своя игра")
			if order[1] == "plot_armor" {
				if _, err := sc.e.UndoLastStep(sc.s, sc.judge, a); err != nil {
					t.Fatal(err)
				}
				sc.spin(a, "ne_shturm")
				sc.expectSteps(a, game.StepChoosePlayer, game.StepSpinGame, game.StepPlay)
			}
		})
	}
}
