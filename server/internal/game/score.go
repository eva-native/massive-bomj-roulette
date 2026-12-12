package game

import (
	"encoding/json"
	"math"
	"slices"
)

// Sources of points written by the engine itself.
const (
	SourceCompletion  = "completion"
	SourceSpeed       = "speed"
	SourceRecord      = "record"
	SourceDropPenalty = "drop_penalty"
	SourceAdjustment  = "judge_adjustment"
	SourcePointGrant  = "judge_point_grant"
)

// Entry is one line of the points ledger.
type Entry struct {
	Player      PlayerID
	Playthrough int64
	Item        int64 // 0 for points of the engine itself
	Source      string
	Points      int
	From        PlayerID // set when the points come from another player's game
}

type rating struct{ min, points int }

var (
	ratingPoints = []rating{{90, 1}, {81, 2}, {76, 3}, {71, 4}, {61, 5}, {51, 6}, {45, 7}, {0, 10}}
	yearPoints   = []rating{{2024, 1}, {2020, 2}, {2016, 3}, {2010, 4}, {2006, 5}, {2001, 7}, {0, 10}}
)

func lookup(table []rating, v int) int {
	for _, r := range table {
		if v >= r.min {
			return r.points
		}
	}
	return 0
}

// BasePoints = HLTB hours + rating points + year points.
func BasePoints(g Game) int {
	return g.HLTB + lookup(ratingPoints, g.Rating) + lookup(yearPoints, g.Year)
}

// Round rounds half away from zero.
func Round(x float64) int { return int(math.Round(x)) }

// ScoreCtx is what a Scorer sees: one item on one playthrough.
type ScoreCtx struct {
	Player PlayerID
	Game   Game
	Base   int
	// Outcome is set only after the judge confirmed it.
	Outcome Outcome
	Hours   float64
	// Status describes multi-game items; Index is 1-based.
	Status Status

	item     *Item
	def      *Def
	settings Settings
}

// Param returns one of the item's parameters as set for this event.
func (c *ScoreCtx) Param(name string) int { return c.settings.Param(c.def, name) }

type Status struct {
	Index int
	Total int
	Chain []ChainGame
}

type ChainGame struct {
	Base    int
	Outcome Outcome // confirmed outcome only
}

func (c *ScoreCtx) Bool(name string) (bool, bool) {
	v, ok := c.item.Input[name].(bool)
	return v, ok
}

func (c *ScoreCtx) Int(name string) (int, bool) { return toInt(c.item.Input[name]) }

// Players reads a list-of-participants field.
func (c *ScoreCtx) Players(name string) []PlayerID {
	return (&Self{item: c.item}).Players(name)
}

func (c *ScoreCtx) InputPlayer(name string) (PlayerID, bool) {
	n, ok := toInt(c.item.Input[name])
	return PlayerID(n), ok
}

// Ledger collects the points of one playthrough.
type Ledger struct {
	owner   PlayerID
	pt      int64
	item    int64
	source  string
	entries []Entry
}

func (l *Ledger) add(p PlayerID, source string, points int) {
	if points == 0 {
		return
	}
	e := Entry{Player: p, Playthrough: l.pt, Item: l.item, Source: source, Points: points}
	if p != l.owner {
		e.From = l.owner
	}
	l.entries = append(l.entries, e)
}

// Add gives points to the owner of the game.
func (l *Ledger) Add(points int) { l.add(l.owner, l.source, points) }

// AddFor gives points to another player.
func (l *Ledger) AddFor(p PlayerID, points int) { l.add(p, l.source, points) }

// AddAs gives the owner points under another source, so they can be cancelled
// together with it («Ни шагу назад» writes its penalty as drop_penalty).
func (l *Ledger) AddAs(source string, points int) { l.add(l.owner, source, points) }

// Cancel removes the owner's points of a source on this game and returns
// their sum.
func (l *Ledger) Cancel(source string) int {
	sum := 0
	l.entries = slices.DeleteFunc(l.entries, func(e Entry) bool {
		if e.Player == l.owner && e.Source == source {
			sum += e.Points
			return true
		}
		return false
	})
	return sum
}

// Score recomputes all points of the event.
func (e *Engine) Score(s *State) []Entry {
	r := e.on(s)
	records := r.records()
	var out []Entry
	for _, pt := range s.Playthroughs {
		out = append(out, r.scorePlaythrough(pt, records)...)
	}
	for _, it := range s.Items {
		if award, ok := r.def(it).Impl.(InventoryAward); ok && it.Placement == PlaceUsed {
			l := Ledger{owner: it.Player, source: it.DefID, item: it.ID}
			l.Add(award.Award(r.self(it, 0)))
			out = append(out, l.entries...)
		}
	}
	for _, grant := range s.PointGrants {
		out = append(out, Entry{Player: grant.Player, Source: SourcePointGrant, Points: grant.Points})
	}
	return out
}

// records maps a game to the fastest confirmed completion (earliest on a tie).
func (r *run) records() map[int64]*Playthrough {
	best := map[int64]*Playthrough{}
	for _, pt := range r.s.Playthroughs {
		if !pt.Confirmed || pt.Outcome != OutcomeCompleted {
			continue
		}
		if b := best[pt.Game]; b == nil || pt.Hours < b.Hours || pt.Hours == b.Hours && pt.Seq < b.Seq {
			best[pt.Game] = pt
		}
	}
	return best
}

func (r *run) scorePlaythrough(pt *Playthrough, records map[int64]*Playthrough) []Entry {
	g := r.s.Game(pt.Game)
	base := BasePoints(*g)
	l := &Ledger{owner: pt.Player, pt: pt.ID}

	outcome := OutcomeNone
	if pt.Confirmed {
		outcome = pt.Outcome
	}
	switch outcome {
	case OutcomeCompleted:
		l.add(pt.Player, SourceCompletion, base)
		l.add(pt.Player, SourceSpeed, max(0, Round(float64(g.HLTB)-pt.Hours))) // never below zero
		if records[pt.Game] == pt {
			l.add(pt.Player, SourceRecord, r.s.Settings.recordPoints())
		}
	case OutcomeDropped:
		l.add(pt.Player, SourceDropPenalty, -base/2)
	}

	var group []*Item
	for _, it := range r.s.Items {
		if it.Placement != PlaceVoided && slices.Contains(it.Chain, pt.ID) {
			group = append(group, it)
		}
	}
	order := map[Kind]int{KindEffect: 0, KindDrop: 1, KindBonus: 2}
	slices.SortStableFunc(group, func(a, b *Item) int {
		if d := order[r.def(a).Kind] - order[r.def(b).Kind]; d != 0 {
			return d
		}
		return int(a.Seq - b.Seq)
	})

	for _, it := range group {
		d := r.def(it)
		sc, ok := d.Impl.(Scorer)
		if !ok || r.blocked(it, group) || d.NeedsConfirm && !it.Confirmed {
			continue
		}
		c := &ScoreCtx{Player: pt.Player, Game: *g, Base: base, Outcome: outcome, Hours: pt.Hours, item: it, def: d, settings: r.s.Settings}
		if d.multiGame() {
			c.Status = r.status(it, pt, d)
		}
		l.item, l.source = it.ID, it.DefID
		sc.Score(c, l)
	}
	if pt.Confirmed && pt.Outcome != OutcomeTech {
		total := Totals(l.entries)[pt.Player]
		for _, it := range group {
			if share, ok := r.def(it).Impl.(ScorePartner); ok && !r.blocked(it, group) {
				if partner := share.Partner(r.self(it, 0)); partner != 0 {
					l.item, l.source = it.ID, it.DefID
					l.AddFor(partner, total)
				}
			}
		}
		if pt.Adjustment != nil {
			l.entries = append(l.entries, Entry{Player: pt.Player, Playthrough: pt.ID, Source: SourceAdjustment, Points: pt.Adjustment.Delta})
		}
	}
	return l.entries
}

// PlaythroughPoints is the owner's ledger sum for this game.
func PlaythroughPoints(entries []Entry, pt *Playthrough) int {
	total := 0
	for _, entry := range entries {
		if entry.Playthrough == pt.ID && entry.Player == pt.Player {
			total += entry.Points
		}
	}
	return total
}

func (e *Engine) PreviewConfirmation(s *State, judge PlayerID, id int64) ([]Entry, error) {
	pt := s.Playthrough(id)
	if pt == nil {
		return nil, ErrNotAllowed
	}
	// Accepting a result edits this report and appends a turn. It can also
	// spend forced choices or move items off a technical drop. Scoring only
	// reads the rest of the snapshot, which is shared to keep the queue cheap.
	cp := *s
	cp.Turns = slices.Clone(s.Turns)
	cp.Playthroughs = slices.Clone(s.Playthroughs)
	report := *pt
	cp.Playthroughs[slices.Index(s.Playthroughs, pt)] = &report
	cp.Items = slices.Clone(s.Items)
	for i, it := range s.Items {
		carried := pt.Outcome == OutcomeTech && slices.Contains(it.Chain, pt.ID)
		forced := it.Player == pt.Player && it.Forced && it.Placement == PlacePocket
		if !carried && !forced {
			continue
		}
		item := *it
		if carried {
			item.Chain = slices.Clone(it.Chain)
		}
		cp.Items[i] = &item
	}
	if err := e.ConfirmGame(&cp, judge, id, true, ""); err != nil {
		return nil, err
	}
	return e.Score(&cp), nil
}

func (r *run) status(it *Item, pt *Playthrough, d *Def) Status {
	st := Status{Total: d.lifetime()}
	for i, id := range it.Chain {
		p := r.s.Playthrough(id)
		if p == nil {
			continue
		}
		cg := ChainGame{Base: BasePoints(*r.s.Game(p.Game))}
		if p.Confirmed {
			cg.Outcome = p.Outcome
		}
		st.Chain = append(st.Chain, cg)
		if id == pt.ID {
			st.Index = i + 1
		}
	}
	return st
}

// Totals sums entries per player.
func Totals(entries []Entry) map[PlayerID]int {
	out := map[PlayerID]int{}
	for _, e := range entries {
		out[e.Player] += e.Points
	}
	return out
}

// Preview is what a game in progress would bring its player with each
// outcome: the change in the player's total, so the drop penalty, its
// cancelling («Парашют»), records and items over several games count exactly
// as Score counts them.
type Preview struct {
	Dropped int
	// CompletedAtHLTB is a completion in exactly the HLTB hours: no speed
	// points; each hour faster adds one.
	CompletedAtHLTB int
}

// PreviewOutcome scores a copy of the state with the playthrough confirmed
// as dropped and as completed in its HLTB hours. The state itself is not
// changed. ok is false when the playthrough is unknown or already finished.
func (e *Engine) PreviewOutcome(s *State, playthroughID int64) (p Preview, ok bool) {
	pt := s.Playthrough(playthroughID)
	if pt == nil || pt.Outcome != OutcomeNone {
		return Preview{}, false
	}
	g := s.Game(pt.Game)
	if g == nil {
		return Preview{}, false
	}
	cp, err := cloneState(s)
	if err != nil {
		return Preview{}, false
	}
	before := Totals(e.Score(cp))[pt.Player]
	cpt := cp.Playthrough(playthroughID)
	cpt.Confirmed = true
	cpt.Outcome, cpt.Hours = OutcomeDropped, 0
	p.Dropped = Totals(e.Score(cp))[pt.Player] - before
	cpt.Outcome, cpt.Hours = OutcomeCompleted, float64(g.HLTB)
	p.CompletedAtHLTB = Totals(e.Score(cp))[pt.Player] - before
	return p, true
}

// cloneState copies the state the way it is saved and loaded, so the copy
// shares nothing with the original.
func cloneState(s *State) (*State, error) {
	b, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	var out State
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
