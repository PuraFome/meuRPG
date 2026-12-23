package play

import (
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// No extra comes out of a damage already rolled that has a second creature (#868): the master undoes the roll, which
// takes back both damages, and it is rolled again without the extra.

// sneakOnTheGoblin is a rogue's cantrip on the goblin, with Brisa beside it, rolled with Sneak Attack. second is the
// label of the second creature, empty for nobody.
func sneakOnTheGoblin(t *testing.T, second string) (a *armed, e *playv1.Encounter, id string) {
	t.Helper()
	rogue := weaponHero{classes: []*charactersv1.ClassLevel{{ClassKey: "class:rogue", Level: 4}, {ClassKey: "class:wizard", Level: 1}}, weapons: []string{"equipment:dagger"}, second: true}
	a, e, _ = vultoFight(t, rogue)
	a.moveTo(t, e, "Brisa", 3, 4)
	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15))
	id = hit.GetPendingDamage().GetId()
	parts := []*playv1.TypedPart{{DamageType: groupPiercing, Sum: 5}, {PartKey: emberKey, Sum: 1}}
	if second != "" {
		parts = append(parts, &playv1.TypedPart{PartKey: "second", Sum: 1})
	}
	a.mustDamage(t, a.caio, e, id, func(r *playv1.RollDamageRequest) {
		extrasMarked([]*playv1.SelectedExtra{{Key: "sneak-attack"}}, parts...)(r)
		if second != "" {
			r.SecondTargetId = a.id(t, second)
		}
	})
	return a, e, id
}

func (a *armed) takeSneak(t *testing.T, e *playv1.Encounter, id string) error {
	t.Helper()
	_, err := a.master.combat.RemoveDamagePart(t.Context(), connect.NewRequest(&playv1.RemoveDamagePartRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), PendingDamageId: id, PartKey: "sneak-attack", Reason: "não vale", IdempotencyKey: newKey(),
	}))
	return err
}

// The refusal changes nothing: applied to an NPC, or waiting for the master on a player's character. The applied one
// stays listed, so the master's screen has where to say why.
func TestAnExtraIsNotTakenOutOfARolledDamageWithASecondCreature(t *testing.T) {
	t.Parallel()
	for name, fight := range map[string]func(t *testing.T) (*armed, *playv1.Encounter, string){
		"applied to an NPC": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			return sneakOnTheGoblin(t, "Vulto")
		},
		"waiting": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a, e, id, _ := takeOutFight(t)
			return a, e, id
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, id := fight(t)
			before, options, seq := a.get(t, a.master), a.mustOptions(t, a.master, e, "Toren"), a.log(t, a.master, e).GetLastSeq()
			wantBlockedBy(t, "RemoveDamagePart()", a.takeSneak(t, e, id), playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_DAMAGE_PART_NOT_REMOVABLE)
			after := a.mustOptions(t, a.master, e, "Toren")
			if !proto.Equal(before, a.get(t, a.master)) || !proto.Equal(options, after) || a.log(t, a.master, e).GetLastSeq() != seq {
				t.Errorf("the refusal changed the combat: %v, was %v", after.GetPendingDamages(), options.GetPendingDamages())
			}
			if len(after.GetPendingDamages()) == 0 {
				t.Error("the master lists no damage for the take-out's place")
			}
		})
	}
}

// The undo takes back both damages, and the roll is made again without the extra.
func TestTheUndoTakesBackBothDamagesAndTheNewRollGoesWithoutTheExtra(t *testing.T) {
	t.Parallel()
	a, e, id := sneakOnTheGoblin(t, "Vulto")
	a.undoLast(t, e)
	goblin, _, _ := a.hp(t, "Goblin")
	vulto, _, _ := a.hp(t, "Vulto")
	a.mustDamage(t, a.caio, e, id, func(r *playv1.RollDamageRequest) {
		typedParts(&playv1.TypedPart{PartKey: partWeapon, Sum: 2}, &playv1.TypedPart{PartKey: emberKey, Sum: 1}, &playv1.TypedPart{PartKey: "second", Sum: 1})(r)
		r.SecondTargetId = a.id(t, "Vulto")
	})
	g, _, _ := a.hp(t, "Goblin")
	v, _, _ := a.hp(t, "Vulto")
	// 2 + 1 and the Dexterity's modifier on the goblin, 1 and the Intelligence's on Vulto.
	if g >= goblin || v >= vulto {
		t.Errorf("after the new roll: Goblin %d (was %d), Vulto %d (was %d); want both damaged", g, goblin, v, vulto)
	}
}

// With nobody picked the damage is like any other, and the extra comes out.
func TestAnExtraComesOutOfARolledDamageWhereNobodyWasPicked(t *testing.T) {
	t.Parallel()
	a, e, id := sneakOnTheGoblin(t, "")
	if err := a.takeSneak(t, e, id); err != nil {
		t.Errorf("RemoveDamagePart() error = %v", err)
	}
}

// Before the roll the extra is left out as always, with a second creature.
func TestAnExtraIsLeftOutBeforeTheRollWithASecondCreature(t *testing.T) {
	t.Parallel()
	a, e, vulto := vultoFight(t, secondWizard())
	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15))
	a.h.roller.queue(3, 4, 5)
	res := a.mustDamage(t, a.caio, e, hit.GetPendingDamage().GetId(), second(vulto))
	if got := res.GetPendingDamage().GetParts(); len(got) != 2 || len(res.GetCastPendingDamages()) != 1 {
		t.Errorf("the damage's parts = %v with %d second damages, want the weapon's and the cantrip's, and one", got, len(res.GetCastPendingDamages()))
	}
}

// A damage already rolled says it took a second creature with the dice of that damage, also once applied: the page has no
// other way to tell which attack's damage it was. It names nobody, and with nobody picked it says nothing.
func TestARolledDamageSaysWithTheSecondDiceThatItTookASecondCreature(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		fight func(t *testing.T) (*armed, *playv1.Encounter, string)
		took  bool
	}{
		"applied to an NPC": {took: true, fight: func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			return sneakOnTheGoblin(t, "Vulto")
		}},
		"waiting": {took: true, fight: func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a, e, id, _ := takeOutFight(t)
			return a, e, id
		}},
		"nobody picked": {fight: func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			return sneakOnTheGoblin(t, "")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, id := tc.fight(t)
			readers := map[string]*user{"the master": a.master}
			if name == "waiting" {
				readers["the attacker's player"] = a.caio // an applied damage is listed to the master alone
			}
			for who, u := range readers {
				var got *playv1.PendingDamage
				for _, p := range a.mustOptions(t, u, e, "Toren").GetPendingDamages() {
					if p.GetId() == id {
						got = p
					}
				}
				if got == nil {
					t.Fatalf("%s lists no damage %s", who, id)
				}
				if d := got.GetSecondDice(); (d != nil) != tc.took || (tc.took && (d.GetDiceCount() != 1 || d.GetDiceSides() != 8)) {
					t.Errorf("%s reads the second dice %v, want them %v", who, d, tc.took)
				}
				if len(got.GetSecondCreatures()) != 0 || got.GetSecondWithinFt() != 0 {
					t.Errorf("%s reads who could be picked on a rolled damage: %v within %d", who, got.GetSecondCreatures(), got.GetSecondWithinFt())
				}
			}
		})
	}
}
