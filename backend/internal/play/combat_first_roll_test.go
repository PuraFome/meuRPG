package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// A table option's bonus on a spell of darts: the first damage roll of the cast takes it, once. An area that is kept
// takes none.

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

// A spell that keeps its area takes no option, whether or not the area deals damage as it appears: none is offered, and
// ticked it is refused with nothing spent.
func TestAnAreaThatIsKeptTakesNoOption(t *testing.T) {
	t.Parallel()
	o := onceOptions()[2]
	for name, tc := range map[string]struct {
		caster optionCaster
		spell  string
		slot   int32
		origin *playv1.SpellOrigin
	}{
		"Spirit Guardians": {dieCleric, spiritGuardiansSpell, 3, at(5, 5)},
		"Wall of Fire":     {wallWizard, wallOfFireKey, 4, at(5, 3)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := newOptionTableOf(t, tc.caster, o.effects...)
			e := g.optionFight(t)
			if got := spellOption(g.mustOptions(t, g.ana, e, "Pensantus"), tc.spell).GetTableOptions(); len(got) != 0 {
				t.Errorf("table options = %v, want none", got)
			}
			_, err := g.cast(t, g.ana, e, "Pensantus", tc.spell, slotOfLevel(tc.slot), nil, func(r *playv1.CastSpellRequest) {
				r.Area = &playv1.CastSpellRequest_Origin{Origin: tc.origin}
				if tc.spell == wallOfFireKey {
					r.Wall = &playv1.SpellWall{Direction: toward(0, -1), Side: playv1.WallSide_WALL_SIDE_LEFT}
				}
				r.SpellOptions = o.ticked(t, g)
			})
			if connect.CodeOf(err) != connect.CodeInvalidArgument {
				t.Errorf("CastSpell(ticked) error = %v, want invalid_argument", err)
			}
			if got := usedSlots(g.vitals(t, g.pens), tc.slot); got != 0 {
				t.Errorf("slots used = %d, want 0", got)
			}
			o.wantUses(t, g, 2)
		})
	}
}
