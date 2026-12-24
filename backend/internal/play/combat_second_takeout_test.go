package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// No extra comes out of a damage already rolled that has a second creature (#868): the master undoes the roll, which
// takes back both damages, and it is rolled again without the extra.

// sneakFight is a rogue's cantrip hit on the goblin, with Vulto beside it and Sneak Attack on offer, not rolled yet.
func sneakFight(t *testing.T) (a *armed, e *playv1.Encounter, hit *playv1.PendingDamage) {
	t.Helper()
	rogue := weaponHero{classes: []*charactersv1.ClassLevel{{ClassKey: "class:rogue", Level: 4}, {ClassKey: "class:wizard", Level: 1}}, weapons: []string{"equipment:dagger"}, second: true}
	a, e, _ = vultoFight(t, rogue)
	a.moveTo(t, e, "Brisa", 3, 4)
	return a, e, a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15)).GetPendingDamage()
}

// sneakOnTheGoblin is that hit rolled with Sneak Attack. second is the label of the second creature, empty for nobody.
func sneakOnTheGoblin(t *testing.T, second string) (a *armed, e *playv1.Encounter, id string) {
	t.Helper()
	a, e, hit := sneakFight(t)
	a.rollWithSneak(t, e, hit.GetId(), second)
	return a, e, hit.GetId()
}

func (a *armed) rollWithSneak(t *testing.T, e *playv1.Encounter, id, second string) {
	t.Helper()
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
}

// rollWithoutSneak rolls the damage as the page does with Sneak Attack unticked. second is the label of the second
// creature, empty for nobody.
func (a *armed) rollWithoutSneak(t *testing.T, e *playv1.Encounter, id, second string) *playv1.RollDamageResponse {
	t.Helper()
	parts := []*playv1.TypedPart{{PartKey: partWeapon, Sum: 2}, {PartKey: emberKey, Sum: 1}}
	if second != "" {
		parts = append(parts, &playv1.TypedPart{PartKey: "second", Sum: 1})
	}
	return a.mustDamage(t, a.caio, e, id, func(r *playv1.RollDamageRequest) {
		extrasMarked(nil, parts...)(r)
		if second != "" {
			r.SecondTargetId = a.id(t, second)
		}
	})
}

func sneakCounted(p *playv1.PendingDamage) bool {
	return slices.ContainsFunc(p.GetPartRolls(), func(r *playv1.DamagePartRoll) bool { return r.GetPartKey() == "sneak-attack" && r.GetCounted() })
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
	a, e, hit := sneakFight(t)
	id := hit.GetId()
	goblin, _, _ := a.hp(t, "Goblin")
	vulto, _, _ := a.hp(t, "Vulto")
	a.rollWithSneak(t, e, id, "Vulto")
	a.undoLast(t, e)
	if g, _, _ := a.hp(t, "Goblin"); g != goblin {
		t.Errorf("after the undo the goblin has %d hit points, want %d", g, goblin)
	}
	if v, _, _ := a.hp(t, "Vulto"); v != vulto {
		t.Errorf("after the undo Vulto has %d hit points, want %d", v, vulto)
	}
	rows, err := a.h.svc.queries.ListCastPendingDamages(t.Context(), playdb.ListCastPendingDamagesParams{EncounterID: e.GetId(), CastID: &id})
	if err != nil || len(rows) != 0 {
		t.Errorf("after the undo the second damage's rows = %v (error %v), want none", rows, err)
	}
	open := a.mustOptions(t, a.caio, e, "Toren").GetPendingDamages()
	if len(open) != 1 || open[0].GetId() != id || open[0].GetStatus() != playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_AWAITING_ROLL {
		t.Errorf("after the undo the open damages = %v, want the hit's alone, waiting for its roll", open)
	}
	res := a.rollWithoutSneak(t, e, id, "Vulto")
	if sneakCounted(res.GetPendingDamage()) {
		t.Errorf("the new roll still has Sneak Attack: %v", res.GetPendingDamage().GetPartRolls())
	}
	g, _, _ := a.hp(t, "Goblin")
	v, _, _ := a.hp(t, "Vulto")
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

// Before the roll the extra is left out as always, with a second creature on the list, picked or not.
func TestAnExtraIsLeftOutBeforeTheRollWithASecondCreature(t *testing.T) {
	t.Parallel()
	for name, second := range map[string]string{"nobody picked": "", "one picked": "Vulto"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, hit := sneakFight(t)
			if !slices.ContainsFunc(hit.GetParts(), func(p *playv1.DamagePart) bool { return p.GetKey() == "sneak-attack" }) || len(hit.GetSecondCreatures()) == 0 {
				t.Fatalf("the hit offers %v with the creatures %v, want Sneak Attack and a second creature", hit.GetParts(), hit.GetSecondCreatures())
			}
			res := a.rollWithoutSneak(t, e, hit.GetId(), second)
			if sneakCounted(res.GetPendingDamage()) || len(res.GetPendingDamage().GetPartRolls()) == 0 {
				t.Errorf("the roll's parts = %v, want them without Sneak Attack", res.GetPendingDamage().GetPartRolls())
			}
			want := 0
			if second != "" {
				want = 1
			}
			if got := res.GetCastPendingDamages(); len(got) != want {
				t.Errorf("second damages = %v, want %d", got, want)
			}
		})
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
				wantSecondDiceRead(t, who, a.listedDamageIn(t, u, e, who, id), tc.took)
			}
		})
	}
}

// listedDamage is the damage of the id in the options of Toren that the user reads.
func (a *armed) listedDamageIn(t *testing.T, u *user, e *playv1.Encounter, who, id string) *playv1.PendingDamage {
	t.Helper()
	var got *playv1.PendingDamage
	for _, p := range a.mustOptions(t, u, e, "Toren").GetPendingDamages() {
		if p.GetId() == id {
			got = p
		}
	}
	if got == nil {
		t.Fatalf("%s lists no damage %s", who, id)
	}
	return got
}

// wantSecondDiceRead checks that a rolled damage says the second creature's dice only if it took one, and lists nobody to
// pick.
func wantSecondDiceRead(t *testing.T, who string, got *playv1.PendingDamage, took bool) {
	t.Helper()
	if d := got.GetSecondDice(); (d != nil) != took || (took && (d.GetDiceCount() != 1 || d.GetDiceSides() != 8)) {
		t.Errorf("%s reads the second dice %v, want them %v", who, d, took)
	}
	if len(got.GetSecondCreatures()) != 0 || got.GetSecondWithinFt() != 0 {
		t.Errorf("%s reads who could be picked on a rolled damage: %v within %d", who, got.GetSecondCreatures(), got.GetSecondWithinFt())
	}
}
