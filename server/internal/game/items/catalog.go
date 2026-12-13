package items

import (
	"fmt"

	"github.com/eva-native/massive-bomj-roulette/server/internal/game"
)

var (
	opponent = field("opponent", "Соперник", game.FieldPlayer, game.RolePlayer)
	won      = field("won", "Победа", game.FieldBool, game.RolePlayer)
	watched  = field("watched", "Посмотрено", game.FieldBool, game.RolePlayer)
)

// Defs returns every item of docs/rules with its mechanics, in the order of
// the documents.
func Defs() []*game.Def {
	byID := map[string]*game.Def{}
	for _, d := range []*game.Def{
		// --- effects: points ---
		FlatPoints("opaaa", 4),
		FlatPoints("plus8", 8),
		FlatPoints("minus3", -3),
		FlatPoints("minus6", -6),
		Text("nothing"),

		// --- effects: points by result ---
		def("sto_k_odnomu", Input(opponent, won), Confirm(), Param("stake", "Ставка", 5, 0, 100), Impl(duel{})),
		def("rps", Input(opponent, won), Confirm(), Param("points", "Очки победителю", 5, 0, 100), Impl(winnerTakes{})),
		def("jester",
			Input(optional(field("meme", "Мемчик (ссылка)", game.FieldURL, game.RolePlayer)),
				field("liked", "Понравился судье", game.FieldBool, game.RoleJudge)),
			Confirm(), Param("points", "Очки за мем", 3, 0, 100), Impl(ifTrue{field: "liked"})),
		def("dendy", Input(field("levels", "Пройдено уровней", game.FieldInt, game.RolePlayer)), Confirm(),
			Param("points", "Очки за уровень", 1, 0, 100), Impl(perUnit{field: "levels"})),
		def("babina", Input(watched), Confirm(), Param("points", "Очки за фильм", 10, 0, 100), Impl(babina{})),
		def("documentary", Input(watched), Confirm(), Param("points", "Очки за документалку", 10, 0, 100), Impl(ifTrue{field: "watched"})),
		def("group_bow", Input(field("late", "Опоздали", game.FieldPlayers, game.RoleJudge)), Confirm(),
			Param("points", "Очки каждому опоздавшему", -5, -100, 0), Impl(eachListed{field: "late"})),

		def("shared_fate", Impl(sharedFate{})),
		def("highscore", Input(field("first", "Первое место", game.FieldBool, game.RolePlayer)), Confirm(),
			Param("points", "Очки за рекорд", 10, 0, 100), Impl(ifTrue{field: "first"})),

		// --- effects: several games ---
		def("no_step_back", Lifetime(3), EndsOnDrop(),
			Param("penalty", "Штраф за дроп, % базы", 100, 0, 200), Param("bonus", "Бонус за три игры, % базы", 30, 0, 100),
			Impl(noStepBack{})),

		// --- effects: game choice ---
		def("borrow_game", Impl(borrowGame{}), func(d *game.Def) { d.BorrowsGamePool = true }),
		def("geralt", Impl(doubleGameSpin{tie: TieChoose})),
		def("smuta", OncePerPlayer(), Special("smuta", "Преисподняя")),
		def("zemsky_sobor", OncePerPlayer(), Special("zemsky_sobor", "Чистилище")),
		def("devil_deal", Impl(deal{})),

		// --- effects: protection and statuses ---
		Blocker("plot_armor", game.KindEffect, game.KindDrop),
		def("putin_vote", Lifetime(game.UntilDone), Impl(putinVote{})),
		def("shrek", Impl(shrek{})),

		// --- effects: rules only ---
		Text("reflex", retired),
		Text("ne_shturm"),
		Text("hungry", WithProof(), retired),
		Text("mc_trup", WithProof()),
		Text("shit_seller", Input(optional(field("target", "Кого выбрал", game.FieldPlayer, game.RolePlayer)))),

		// --- bonuses ---
		def("pocket_ace", Use(game.UseAnytime), Impl(pocketAce{})),
		def("alphabet", Use(game.UseAfterSpin), Impl(alphabet{})),
		def("pick_debuff", Use(game.UseAnytime), Impl(pickItem{step: game.StepSpinDrop})),
		def("pick_item", Use(game.UseAnytime), Impl(pickItem{step: game.StepSpinItems})),
		def("deadline", Param("points", "Очки за дедлайн", 15, 0, 100), Impl(deadline{})),
		def("vampirism", Input(opponent), Confirm(), Param("points", "Сколько очков забрать", 3, 0, 100), Impl(vampirism{})),
		def("parachute", Impl(parachute{})),
		def("friend_assist", Input(field("helper", "Помощник", game.FieldPlayer, game.RolePlayer)), Confirm(),
			Param("percent", "Доля помощнику, % базы", 50, 0, 100), Impl(helperShare{})),
		def("lucky_wheel", Use(game.UseInsteadOfGameSpin), Impl(luckyWheel{})),
		def("reroll", Use(game.UseAfterSpin), Impl(reroll{})),
		def("vault_born", Blocks(game.KindEffect, game.KindDrop)),
		Text("skip_cutscenes"),
		Text("cheater"),
		Text("easy_mode"),
		Text("wiki"),
		def("lawsuit", Use(game.UseAnytime), Confirm(), Input(
			field("target", "Чью игру судим", game.FieldPlayer, game.RolePlayer),
			field("verdict", "Решение судьи", game.FieldText, game.RoleJudge),
		)),

		// --- drop debuffs ---
		Text("veteran"),
		Blocker("self_sufficient", game.KindBonus),
		Text("immigrant"),
		Text("scary"),
		Text("anthem", retired),
		Text("vlad"),
		Text("shutdown"),
		Text("one_punch", retired),
		Text("ost"),
		Text("retro_vibe"),
		Text("outcast"),
		Text("kiosk_charged"),
		Text("game_journalist"),
	} {
		if _, dup := byID[d.ID]; dup {
			panic(fmt.Sprintf("items: %q is defined twice", d.ID))
		}
		byID[d.ID] = d
	}

	// Keep the order of docs/rules; every item there must have a definition.
	out := make([]*game.Def, 0, len(textOrder))
	for _, id := range textOrder {
		d, ok := byID[id]
		if !ok {
			panic(fmt.Sprintf("items: %q from docs/rules has no definition", id))
		}
		out = append(out, d)
		delete(byID, id)
	}
	for id := range byID {
		panic(fmt.Sprintf("items: %q is not in docs/rules", id))
	}
	return out
}

func retired(d *game.Def) { d.Retired = true }

// NewCatalog keeps old definitions addressable by saved turns and out of the
// playable catalogue. Their names are still needed by historical records.
func NewCatalog() (*game.Catalog, error) {
	return game.NewCatalog(append(Defs(),
		&game.Def{ID: "johnny", Name: "ДЖОННИ ДВЕ КРУТКИ", Kind: game.KindDrop, Retired: true,
			Concept: "Прокрути колесо игр ещё раз. Из двух выпавших игр выбери самую долгую. Если у них одинаковые часы HLTB, играй во вторую.",
			Impl:    doubleGameSpin{tie: TieSecond}},
		&game.Def{ID: "not_casual", Name: "Я НЕ СРАННЫЙ КАЗУААААААААААААААААААААААААААЛ!", Kind: game.KindDrop, Retired: true,
			Concept: "Пройди игру на повышенной сложности. В отличие от эффекта «Закаленный ветеран», реролла нет."},
		&game.Def{ID: "papich", Name: "Играй как Папич", Kind: game.KindDrop, Retired: true,
			Concept: "Если в игре стандартное передвижение на WASD, переключи управление на стрелочки."},
	)...)
}
