package game

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
)

type Kind string

const (
	KindEffect Kind = "effect"
	KindBonus  Kind = "bonus"
	KindDrop   Kind = "drop"
)

// UseMode says when and how a player may use an item by hand.
type UseMode string

const (
	UseNone UseMode = ""
	// UsePlaythrough: a pocket bonus attached to the current game («Парашют»).
	UsePlaythrough UseMode = "playthrough"
	// UseAfterSpin: a pocket bonus used right after a spin («Реролл»).
	UseAfterSpin UseMode = "after_spin"
	// UseInsteadOfGameSpin: a pocket bonus used instead of the game spin («Колесо удачи»).
	UseInsteadOfGameSpin UseMode = "instead_of_game_spin"
	// UseOffer: an optional action of an effect on its game («Сделка», «Ветеран»).
	UseOffer UseMode = "offer"
	// UseAnytime: a pocket bonus used at any moment of the turn («Геймерский Иск»).
	UseAnytime UseMode = "anytime"
)

type FieldType string

const (
	FieldBool    FieldType = "bool"
	FieldInt     FieldType = "int"
	FieldText    FieldType = "text"
	FieldURL     FieldType = "url"
	FieldPlayer  FieldType = "player"
	FieldPlayers FieldType = "players"
)

type Role string

const (
	RolePlayer Role = "player"
	RoleJudge  Role = "judge"
)

// Field is one input of an item, filled by the player or by the judge.
type Field struct {
	Name     string
	Label    string
	Type     FieldType
	By       Role
	Optional bool
}

// UntilDone keeps an item active until its hook calls Self.Finish.
const UntilDone = -1

// Def describes an item. Behaviour beyond the plain fields lives in Impl,
// which implements any of the hook interfaces below.
type Def struct {
	ID      string
	Name    string
	Concept string // rule text, must match docs/rules
	Kind    Kind
	Weight  int  // default wheel weight; events may override
	Retired bool // existing instances remain usable; never offered again

	// Lifetime is the number of games the item works on (0 or 1 = one game),
	// or UntilDone.
	Lifetime      int
	EndsOnDrop    bool
	OncePerPlayer bool
	Blocks        []Kind
	Use           UseMode
	Proof         bool // needs a proof link
	NeedsConfirm  bool // its points count only after the judge confirms
	Input         []Field
	// SpecialGames identifies a judge-managed pool outside the regular wheel.
	SpecialGames []SpecialGame
	// BorrowsGamePool competes with private pools for the first pool choice.
	BorrowsGamePool bool
	// Params are numbers of the rule an event may change (points, percents).
	Params []Param

	Impl any
}

// Param is a number in an item's rule that events may override.
type Param struct {
	Name     string
	Label    string
	Default  int
	Min, Max int
}

func (d *Def) param(name string) *Param {
	for i := range d.Params {
		if d.Params[i].Name == name {
			return &d.Params[i]
		}
	}
	return nil
}

// SpecialGame identifies a private game pool.
type SpecialGame struct {
	Key   string
	Title string
}

func (d *Def) lifetime() int {
	if d.Lifetime == 0 {
		return 1
	}
	return d.Lifetime
}

func (d *Def) multiGame() bool { return d.Lifetime > 1 }

func (d *Def) blocks(k Kind) bool { return slices.Contains(d.Blocks, k) }

func (d *Def) field(name string) *Field {
	for i := range d.Input {
		if d.Input[i].Name == name {
			return &d.Input[i]
		}
	}
	return nil
}

// --- hooks --------------------------------------------------------------------
//
// An item implements only the hooks it needs. Each hook receives only the
// operations it is allowed to perform, so the compiler enforces what a hook
// may change. Hooks keep no state of their own between calls: anything they
// must remember goes into the item state (Self.SetState).

// Roller runs when the item falls out of a wheel.
type Roller interface {
	Roll(c *Ctx, t *TurnOps, self *Self)
}

// ItemRolledListener runs when the same player rolls another item while this
// one is waiting for its game or still active («Подарок судьбы»).
type ItemRolledListener interface {
	OnItemRolled(c *Ctx, rolled *RolledItem, self *Self)
}

// GameWheelShaper narrows the game wheel before a game spin.
type GameWheelShaper interface {
	ShapeGameWheel(c *Ctx, w *GameWheel, self *Self)
}

// GameSpunHandler runs after every game spin of the turn.
type GameSpunHandler interface {
	OnGameSpun(c *Ctx, t *TurnOps, self *Self)
}

// Attacher runs when the game is final and the item is attached to it.
type Attacher interface {
	OnAttach(c *Ctx, t *TurnOps, self *Self)
}

// StepDoneHandler runs when a step added by this item is done.
type StepDoneHandler interface {
	OnStepDone(c *Ctx, step Step, self *Self)
}

// UseChecker refines whether the item can be used right now.
type UseChecker interface {
	CanUse(c *Ctx, self *Self) error
}

// User runs when the player uses the item.
type User interface {
	OnUse(c *Ctx, u *UseOps, self *Self) error
}

// Scorer adds points. It must be a pure function of its arguments.
type Scorer interface {
	Score(c *ScoreCtx, l *Ledger)
}

// InventoryAward awards points on activation, independently of a playthrough.
type InventoryAward interface {
	Award(self *Self) int
	Activate(self *Self)
}

// ItemWheelChooser converts its next matching wheel into a choice when forced.
type ItemWheelChooser interface{ WheelStep() StepKind }

// ScorePartner receives a copy of the final owner score after all modifiers.
type ScorePartner interface{ Partner(self *Self) PlayerID }

// Noter adds a short note to the item's card («Часть 2», the rolled movie).
type Noter interface {
	Note(c *Ctx, self *Self) string
}

// --- catalog ------------------------------------------------------------------

type Catalog struct {
	defs  map[string]*Def
	order []*Def
}

func NewCatalog(defs ...*Def) (*Catalog, error) {
	c := &Catalog{defs: map[string]*Def{}}
	for _, d := range defs {
		if err := validateDef(d); err != nil {
			return nil, err
		}
		if _, dup := c.defs[d.ID]; dup {
			return nil, fmt.Errorf("catalog: duplicate item %q", d.ID)
		}
		c.defs[d.ID] = d
		c.order = append(c.order, d)
	}
	return c, nil
}

func validateDef(d *Def) error {
	switch {
	case d.ID == "" || d.Name == "":
		return fmt.Errorf("catalog: item %q: id and name are required", d.ID)
	case d.Kind != KindEffect && d.Kind != KindBonus && d.Kind != KindDrop:
		return fmt.Errorf("catalog: item %q: unknown kind %q", d.ID, d.Kind)
	case d.Weight < 0:
		return fmt.Errorf("catalog: item %q: negative weight", d.ID)
	case d.Kind == KindBonus && d.Use == UseOffer:
		return fmt.Errorf("catalog: item %q: offers are for effects", d.ID)
	case d.Kind != KindBonus && d.Use != UseNone && d.Use != UseOffer:
		return fmt.Errorf("catalog: item %q: only bonuses go to the pocket", d.ID)
	}
	if _, ok := d.Impl.(User); d.Use != UseNone && d.Use != UsePlaythrough && d.Use != UseAnytime && !ok {
		return fmt.Errorf("catalog: item %q: use mode %q needs an OnUse hook", d.ID, d.Use)
	}
	for _, f := range d.Input {
		if f.Name == "" || (f.By != RolePlayer && f.By != RoleJudge) {
			return fmt.Errorf("catalog: item %q: bad input field %+v", d.ID, f)
		}
	}
	seen := map[string]bool{}
	for _, p := range d.Params {
		if p.Name == "" || seen[p.Name] || p.Min > p.Max || p.Default < p.Min || p.Default > p.Max {
			return fmt.Errorf("catalog: item %q: bad param %+v", d.ID, p)
		}
		seen[p.Name] = true
	}
	return nil
}

func (c *Catalog) Def(id string) *Def { return c.defs[id] }

// All returns the items in catalog order.
func (c *Catalog) All() []*Def { return c.order }

// engineRules is the version of the rules built into the engine (turns,
// scoring). Bump it when they change so running events note the change.
// 2: speed record +5 by default, technical drop.
// 3: speed points never go below zero.
// 4: selected item wheels, matching-title rerolls, shared scores and inventory awards.
// 5: rewinds release alphabet filters and replacement spins honor forced choices.
// 8: recover empty game choices narrowed by Alphabet.
const engineRules = 12 // closed-pool roll excludes new borrow rolls; blocked forced game choices

// Fingerprint identifies this version of the rules: the engine's rules, item
// texts, flags, fields, parameters and the mechanics' type and settings. It
// changes when any of those change; changes inside hook code are not seen.
func (c *Catalog) Fingerprint() string {
	type entry struct {
		ID, Name, Concept, Kind string
		Weight, Lifetime        int
		EndsOnDrop, Once        bool
		NeedsConfirm, Proof     bool
		Retired                 bool
		BorrowsGamePool         bool
		Blocks                  []Kind
		Use                     UseMode
		Input                   []Field
		Params                  []Param
		Special                 []SpecialGame
		Impl                    string
	}
	var all []entry
	for _, d := range c.order {
		all = append(all, entry{
			ID: d.ID, Name: d.Name, Concept: d.Concept, Kind: string(d.Kind), Weight: d.Weight, Lifetime: d.Lifetime,
			EndsOnDrop: d.EndsOnDrop, Once: d.OncePerPlayer, NeedsConfirm: d.NeedsConfirm, Proof: d.Proof,
			Retired: d.Retired, BorrowsGamePool: d.BorrowsGamePool,
			Blocks: d.Blocks, Use: d.Use, Input: d.Input, Params: d.Params, Special: d.SpecialGames,
			Impl: fmt.Sprintf("%T %+v", d.Impl, d.Impl),
		})
	}
	b, _ := json.Marshal(struct {
		Engine int
		Items  []entry
	}{engineRules, all})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:12]
}
