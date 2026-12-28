package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// A table option's bonus on a spell of darts or on an area: the first damage roll of the cast takes it, once.

var wallWizard = optionCaster{class: "class:wizard", level: 7, subLevel: 2, cantrips: []string{fireBolt}, spells: []string{wallOfFireKey}}

// onceOption is a bonus: a fixed one, a die that is always on or a die that costs a use. face is what its die rolls, and
// add what it adds to the damage of the tests below.
type onceOption struct {
	name    string
	effects []*rulesv1.TableEffect
	paid    bool
	face    []int
	add     int32
}

func onceOptions() []onceOption {
	fixed := &rulesv1.TableEffect{Type: "spell_modifier", AppliesTo: rules.SpellAppliesDamageSpell, SpellChange: rules.SpellChangeBonusDamage, Value: "1"}
	paid := dieEffect("")
	paid.Resource = emberUses
	return []onceOption{
		{name: "a fixed bonus", effects: []*rulesv1.TableEffect{fixed}, add: 1},
		{name: "an always-on die", effects: []*rulesv1.TableEffect{dieEffect("")}, face: []int{1}, add: 1},
		{name: "a die that costs a use", effects: []*rulesv1.TableEffect{emberResource(), paid}, paid: true, face: []int{1}, add: 1},
	}
}

func (o onceOption) ticked(t *testing.T, g *optionTable) []*playv1.SpellOptionChoice {
	t.Helper()
	if !o.paid {
		return nil
	}
	return []*playv1.SpellOptionChoice{{Key: g.featureKey(t)}}
}

func (o onceOption) wantUses(t *testing.T, g *optionTable, left int32) {
	t.Helper()
	if o.paid && g.usesLeft(t) != left {
		t.Errorf("uses left = %d, want %d", g.usesLeft(t), left)
	}
}

func TestTheFirstDartsRolledTakeTheOptionOnce(t *testing.T) {
	t.Parallel()
	for _, o := range onceOptions() {
		t.Run(o.name, func(t *testing.T) {
			t.Parallel()
			g := newOptionTableOf(t, rayWizard, o.effects...)
			e := g.optionFight(t)
			cast := func(targets ...*playv1.SpellTarget) []*playv1.PendingDamage {
				return g.mustCast(t, g.ana, e, "Pensantus", magicMissileSpell, slotOfLevel(1), targets, func(r *playv1.CastSpellRequest) {
					r.SpellOptions = o.ticked(t, g)
				}).GetCast().GetPendingDamages()
			}
			// Two actions, two undos: the roll's first, then the cast's, which gives the use back.
			g.undoes(t, "the darts at one target", func() {
				p := cast(darts(g.armed, t, "Capitão Goblin", 3))
				o.wantUses(t, g, 1)
				g.undoes(t, "the darts' roll", func() {
					g.rollRay(t, e, p[0].GetId(), append([]int{2, 2, 2}, o.face...), 9+o.add, true)
				})
				o.wantUses(t, g, 1)
			})
			o.wantUses(t, g, 2)
			p := cast(darts(g.armed, t, "Goblin", 1), darts(g.armed, t, "Capitão Goblin", 2))
			if len(p) != 2 {
				t.Fatalf("pending damages = %v, want one for each target", p)
			}
			g.wantDieOffered(t, e, true, p[0].GetId(), p[1].GetId())
			g.rollRay(t, e, p[1].GetId(), append([]int{2, 2}, o.face...), 6+o.add, true)
			g.wantDieOffered(t, e, false, p[0].GetId())
			g.rollRay(t, e, p[0].GetId(), []int{2}, 3, false)
		})
	}
}

// castWallOfFire lays the wall north from (5,3), where the Goblin stands.
func (g *optionTable) castWallOfFire(t *testing.T, e *playv1.Encounter, o onceOption) {
	t.Helper()
	ones := make([]int, 14) // the saves fail and every die is a 1
	for i := range ones {
		ones[i] = 1
	}
	g.h.roller.queue(ones...)
	g.mustCast(t, g.ana, e, "Pensantus", wallOfFireKey, slotOfLevel(4), nil, func(r *playv1.CastSpellRequest) {
		r.Area = &playv1.CastSpellRequest_Origin{Origin: at(5, 3)}
		r.Wall = &playv1.SpellWall{Direction: toward(0, -1), Side: playv1.WallSide_WALL_SIDE_LEFT}
		r.SpellOptions = o.ticked(t, g)
	})
}

// lost is what the Goblin (7) and the Capitão (27) lost.
func (g *optionTable) lost(t *testing.T) int32 {
	t.Helper()
	goblin, _, _ := g.hp(t, "Goblin")
	capitao, _, _ := g.hp(t, "Capitão Goblin")
	return 7 - goblin + 27 - capitao
}

func TestOnlyOneCreatureOfAWallTakesTheOptionAsItAppears(t *testing.T) {
	t.Parallel()
	for _, o := range onceOptions() {
		for name, tc := range map[string]struct {
			capitao [2]int32
			damage  int32 // 5d8 of ones for each creature inside
		}{"one creature inside": {[2]int32{9, 9}, 5}, "two inside": {[2]int32{5, 2}, 10}} {
			t.Run(o.name+", "+name, func(t *testing.T) {
				t.Parallel()
				g := newOptionTableOf(t, wallWizard, o.effects...)
				e := g.optionFight(t)
				g.stand(t, map[string][2]int32{"Capitão Goblin": tc.capitao, "Toren": {8, 9}, "Brisa": {7, 9}})
				g.castWallOfFire(t, e, o)
				o.wantUses(t, g, 1)
				if got := g.lost(t); got != tc.damage+o.add {
					t.Errorf("hit points lost = %d, want %d: the option once", got, tc.damage+o.add)
				}
				// The undo of the cast gives back what it spent; the damage the area did is no part of it.
				if err := g.undo(t, g.master, e, g.log(t, g.master, e).GetUndoableEventId()); err != nil {
					t.Fatalf("UndoLastAction() error = %v", err)
				}
				o.wantUses(t, g, 2)
				if got := usedSlots(g.vitals(t, g.pens), 4); got != 0 {
					t.Errorf("slots used = %d, want 0", got)
				}
			})
		}
	}
}

// The wall's later damage is not the cast's roll.
func TestTheLaterDamageOfAWallTakesNoOption(t *testing.T) {
	t.Parallel()
	for _, o := range onceOptions() {
		t.Run(o.name, func(t *testing.T) {
			t.Parallel()
			g := newOptionTableOf(t, wallWizard, o.effects...)
			e := g.optionFight(t)
			g.stand(t, map[string][2]int32{"Toren": {8, 9}, "Brisa": {7, 9}})
			g.castWallOfFire(t, e, o)
			g.passTo(t, e, "Goblin")
			g.mustEndTurn(t, g.master, e) // it ends its turn inside the wall
			later := g.mustOptions(t, g.ana, e, "Pensantus").GetPendingDamages()
			if len(later) != 1 || later[0].GetBonus() != 0 || len(later[0].GetParts()) != 0 {
				t.Errorf("later damage = %v, want 5d8 alone", later)
			}
		})
	}
}

// An area that deals no damage as it appears has no roll to take a bonus: the option is not offered, and ticked it is
// refused with nothing spent.
func TestAnAreaWithNoDamageAsItAppearsTakesNoOption(t *testing.T) {
	t.Parallel()
	o := onceOptions()[2]
	g := newOptionTableOf(t, dieCleric, o.effects...)
	e := g.optionFight(t)
	if got := spellOption(g.mustOptions(t, g.ana, e, "Pensantus"), spiritGuardiansSpell).GetTableOptions(); len(got) != 0 {
		t.Errorf("table options of Spirit Guardians = %v, want none", got)
	}
	_, err := g.cast(t, g.ana, e, "Pensantus", spiritGuardiansSpell, slotOfLevel(3), nil, func(r *playv1.CastSpellRequest) {
		r.Area = &playv1.CastSpellRequest_Origin{Origin: at(5, 5)}
		r.SpellOptions = o.ticked(t, g)
	})
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("CastSpell(ticked) error = %v, want invalid_argument", err)
	}
	if got := usedSlots(g.vitals(t, g.pens), 3); got != 0 {
		t.Errorf("slots used = %d, want 0", got)
	}
	o.wantUses(t, g, 2)
}
