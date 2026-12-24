package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
)

// What a change lets go of when a concentration ends in it, on a map with the fog of war: a hold, an offered opportunity
// attack and a held question, and who is told. These need the database.

// holdBy writes the hold of grappler on grappled, kept from as far as they stand.
func (a *armed) holdBy(t *testing.T, grappler, grappled string) {
	t.Helper()
	a.execSQL(t, `UPDATE combatants SET conditions = '{condition:grappled}' WHERE id = $1`, a.id(t, grappled))
	a.execSQL(t, `INSERT INTO combat_holds (grappled_id, encounter_id, grappler_id, created_at, taken_ft)
		SELECT id, encounter_id, $2, now(), 500 FROM combatants WHERE id = $1`, a.id(t, grappled), a.id(t, grappler))
}

// offerBy writes a pending offer of reactor's attack on mover, made by hand.
func (a *armed) offerBy(t *testing.T, mover, reactor string) {
	t.Helper()
	a.execSQL(t, `INSERT INTO opportunity_offers (encounter_id, move_id, mover_id, reactor_id, created_at)
		SELECT encounter_id, gen_random_uuid(), id, $2, now() FROM combatants WHERE id = $1`, a.id(t, mover), a.id(t, reactor))
}

// offerFrom is offerBy for a mover that left the square.
func (a *armed) offerFrom(t *testing.T, mover, reactor string, col, row int) {
	t.Helper()
	a.offerBy(t, mover, reactor)
	a.execSQL(t, `UPDATE opportunity_offers SET left_col = $2, left_row = $3 WHERE mover_id = $1`, a.id(t, mover), col, row)
}

// wantOffers checks how many offers the user reads.
func (a *armed) wantOffers(t *testing.T, u *user, want int) {
	t.Helper()
	if got := a.get(t, u).GetOpportunityOffers(); len(got) != want {
		t.Errorf("offers = %v, want %d", got, want)
	}
}

// wantGrappled checks whether the user reads the combatant as grappled.
func (a *armed) wantGrappled(t *testing.T, u *user, label string, want bool) {
	t.Helper()
	if got := slices.Contains(byLabel(t, a.get(t, u), label).GetConditions(), contestrule.CondGrappled); got != want {
		t.Errorf("%s is grappled = %v, want %v", label, got, want)
	}
}

// capitaoConcentrates is the staged cave, the Capitão concentrating in the dark.
func capitaoConcentrates(t *testing.T) (*fogCave, *playv1.Encounter) {
	t.Helper()
	f := newFogCave(t)
	f.fight(t)
	f.stage(t)
	f.concentrate(t, "Capitão Goblin", "spell:hold-person")
	e := f.get(t, f.master)
	return f, e
}

// capitaoEndings are the master's two ways to end the Capitão's concentration that also let go of what it holds.
var capitaoEndings = map[string]func(t *testing.T, f *fogCave, e *playv1.Encounter){
	"a condition": func(t *testing.T, f *fogCave, e *playv1.Encounter) {
		t.Helper()
		f.setConditions(t, e, "Capitão Goblin", "condition:stunned")
	},
	"hit points at zero": capitaoFalls,
}

func capitaoFalls(t *testing.T, f *fogCave, e *playv1.Encounter) {
	t.Helper()
	if _, err := f.adjustHP(t, e, "Capitão Goblin", damageHP(500)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
}

func TestWhatAChangeLetsGoOfOnAFogMap(t *testing.T) {
	t.Parallel()
	for road, end := range capitaoEndings {
		t.Run("a hold on a character, "+road, func(t *testing.T) {
			t.Parallel()
			f, e := capitaoConcentrates(t)
			f.holdBy(t, "Capitão Goblin", "Toren")
			f.wantGrappled(t, f.caio, "Toren", true)
			f.wantTold(t, everyPlayer, everyPlayer, func() { end(t, f, e) })
			f.wantGrappled(t, f.caio, "Toren", false)
		})
		t.Run("an offer to the creature, "+road, func(t *testing.T) {
			t.Parallel()
			f, e := capitaoConcentrates(t)
			f.offerBy(t, "Toren", "Capitão Goblin")
			f.wantOffers(t, f.caio, 1)
			f.wantTold(t, "caio ana", "caio ana", func() { end(t, f, e) })
			f.wantOffers(t, f.caio, 0)
		})
	}
	// The mover's offer waits while it stands: only a mover that falls drops it.
	t.Run("an offer on the creature, hit points at zero", func(t *testing.T) {
		t.Parallel()
		f, e := capitaoConcentrates(t)
		f.offerFrom(t, "Capitão Goblin", "Toren", 7, 7)
		f.wantOffers(t, f.caio, 1)
		f.wantTold(t, "caio ana", "caio ana", func() { capitaoFalls(t, f, e) })
		f.wantOffers(t, f.caio, 0)
	})
	// An offer by hand has no square: caio's page shows it only while caio sees the creature.
	t.Run("an offer by hand on a creature in the dark", func(t *testing.T) {
		t.Parallel()
		f, e := capitaoConcentrates(t)
		f.offerBy(t, "Capitão Goblin", "Toren")
		f.wantOffers(t, f.caio, 0)
		f.wantTold(t, "ana", "ana", func() { capitaoFalls(t, f, e) })
		f.wantOffers(t, f.caio, 0)
	})
	t.Run("an offer on a creature marked hidden after it left the square", func(t *testing.T) {
		t.Parallel()
		f, e := capitaoConcentrates(t)
		f.offerFrom(t, "Capitão Goblin", "Toren", 7, 7)
		f.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, f.id(t, "Capitão Goblin"))
		f.wantOffers(t, f.caio, 0)
		f.wantTold(t, "", "", func() { capitaoFalls(t, f, e) })
		f.wantOffers(t, f.caio, 0)
	})
	// The character that holds reads the drag in its own movement.
	t.Run("a hold by a character, hit points at zero", func(t *testing.T) {
		t.Parallel()
		f, e := capitaoConcentrates(t)
		f.holdBy(t, "Toren", "Capitão Goblin")
		reach := func() int {
			res, err := f.caio.combat.GetMoveOptions(t.Context(), connect.NewRequest(&playv1.GetMoveOptionsRequest{
				CampaignId: f.campaignID, EncounterId: e.GetId(), CombatantId: f.id(t, "Toren"),
			}))
			if err != nil {
				t.Fatalf("GetMoveOptions() error = %v", err)
			}
			return len(res.Msg.GetReachable())
		}
		before := reach()
		f.wantPlayersHeard(t, "caio ana", func() { capitaoFalls(t, f, e) })
		if after := reach(); after <= before {
			t.Errorf("Toren reaches %d squares before and %d after, want more", before, after)
		}
	})
	// A roll held for its player's answer, against a target that then went into the dark.
	t.Run("a held question, hit points at zero", func(t *testing.T) {
		t.Parallel()
		f := newFogCaveWith(t, newCaveOf(t, 3, []string{burningHands}, func(a *armed) *charactersv1.Character {
			return a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:halfling", 2,
				&rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}, []string{battleaxe}, nil)
		}))
		f.fight(t)
		f.mustMove(t, f.master, "Capitão Goblin", 7, 7)
		f.h.roller.queue(1)
		res, err := f.attack(t, f.caio, f.get(t, f.master), "Toren", battleaxe, "Capitão Goblin", inAppRoll)
		if err != nil || res.GetHeldRollOffer().GetHoldId() == "" {
			t.Fatalf("the attack = %v, %v; want the question", res, err)
		}
		f.mustMove(t, f.master, "Capitão Goblin", 16, 7)
		f.concentrate(t, "Capitão Goblin", "spell:hold-person")
		e := f.get(t, f.master)
		f.wantTold(t, "caio ana", "caio ana", func() { capitaoFalls(t, f, e) })
		if got := f.listHeldRolls(t, f.caio); len(got) != 0 {
			t.Errorf("held questions = %v, want none", got)
		}
	})
}

// The same, when the end comes with the late answer of a kept save: Draco falls to the damage of its area.
func TestWhatALateAnswerLetsGoOfOnAFogMap(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		setup func(t *testing.T, a *armed)
		told  string
		check func(t *testing.T, f *fogCave, gone bool)
	}{
		"a hold on a character": {
			setup: func(t *testing.T, a *armed) {
				t.Helper()
				a.holdBy(t, "Draco", "Brisa")
			}, told: everyPlayer,
			check: func(t *testing.T, f *fogCave, gone bool) {
				t.Helper()
				f.wantGrappled(t, f.bia, "Brisa", !gone)
			},
		},
		"an offer to the creature": {
			setup: func(t *testing.T, a *armed) {
				t.Helper()
				a.offerBy(t, "Brisa", "Draco")
			}, told: "caio bia",
			check: func(t *testing.T, f *fogCave, gone bool) {
				t.Helper()
				f.wantOffers(t, f.bia, map[bool]int{false: 1, true: 0}[gone])
			},
		},
		"an offer on the creature": {
			setup: func(t *testing.T, a *armed) {
				t.Helper()
				a.offerFrom(t, "Draco", "Pensantus", 13, 8)
			}, told: "caio ana",
			check: func(t *testing.T, f *fogCave, gone bool) {
				t.Helper()
				f.wantOffers(t, f.ana, map[bool]int{false: 1, true: 0}[gone])
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := lateAnswerOnAFogMap(t, func(t *testing.T, a *armed) {
				t.Helper()
				a.concentrate(t, "Draco", "spell:hold-person")
				a.execSQL(t, `UPDATE combatants SET hp_current = 1 WHERE id = $1`, a.id(t, "Draco"))
			})
			w := f.windowOf(t, f.master, resistKind)
			tc.setup(t, f.armed)
			tc.check(t, f, false)
			f.wantPlayersHeard(t, tc.told, func() { f.mustResist(t, w) })
			tc.check(t, f, true)
		})
	}
}
