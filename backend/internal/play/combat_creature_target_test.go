package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A character's creature is a target like the character (#1145): a monster's rider and the save an effect asks again on
// damage reach it, with its own saves and immunities, and the master rolls them. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

const (
	laughterKey = "spell:hideous-laughter"
	proneKey    = "condition:prone"
	grappledKey = "condition:grappled"
	swarmKey    = "monster:swarm-of-rats" // immune to prone and to grappled (SRD 5.1)
)

func TestCreatureTarget_AMonstersRiderIsOfferedOnACharactersCreature(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		monster string
		want    wantedRider
	}{
		"a wolf's bite": {wolfCreature, wantedRider{action: "monster:wolf#bite", saveDC: 11, condition: proneKey}},
		"a crocodile's": {"monster:crocodile", wantedRider{action: "monster:crocodile#bite", escapeDC: 12, condition: grappledKey}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, monster := preyFight(t, wolfCreature, tc.monster)
			a.bitePrey(t, e, monster, "basic:0")
			o := a.wantCreatureOffer(t, monster, preyLabel, tc.want)
			if got := a.get(t, a.bia).GetHitRiders(); len(got) != 0 {
				t.Errorf("the creature's player reads the offers %v, want none", got)
			}
			a.applyOffer(t, e, o, preyLabel, tc.want)
			a.wantNoDC(t, a.bia)
			if tc.want.saveDC == 0 {
				return
			}
			// The master has the server roll the save; the creature's player reads the roll, another player does not.
			if mine := a.lastRiderLineOf(t, a.bia); mine.GetD20() != 1 {
				t.Errorf("the creature's player reads %v, want the roll", mine)
			}
			if other := a.lastRiderLineOf(t, a.ana); other.GetD20() != 0 || other.GetNumbers() {
				t.Errorf("another player reads %v, want the result alone", other)
			}
		})
	}
}

// A creature's own immunities hold: the save is rolled and nothing is given.
func TestCreatureTarget_AnImmuneCreatureGetsNoCondition(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ monster, condition string }{
		"prone": {wolfCreature, proneKey}, "grappled": {"monster:crocodile", grappledKey},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, monster := preyFight(t, swarmKey, tc.monster)
			a.bitePrey(t, e, monster, "basic:0")
			offers := a.creatureOffers(t)
			if len(offers) != 1 {
				t.Fatalf("offers = %v, want one", offers)
			}
			a.h.roller.queue(1)
			after, err := a.useRider(t, a.master, e, offers[0].GetId(), playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY)
			if err != nil {
				t.Fatalf("UseHitRider(apply) error = %v", err)
			}
			if hasCondition(after, t, preyLabel, tc.condition) {
				t.Errorf("conditions = %v, want no %s", byLabel(t, after, preyLabel).GetConditions(), tc.condition)
			}
		})
	}
}

// A hit that downs the creature has no save to ask and opens none for an effect on it.
func TestCreatureTarget_ADownedCreatureIsAskedNothing(t *testing.T) {
	t.Parallel()
	a, e, wolf := preyFight(t, "monster:owl", wolfCreature)
	a.mustAddEffect(t, e, laughterKey, []string{preyLabel}, a.rounds(t, 10, "Pensantus"))
	a.bitePronePrey(t, e, wolf)
	a.wantNoCreatureOffer(t)
	if w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); w != nil {
		t.Errorf("a save is asked of a downed creature: %v", w)
	}
}

// Hideous Laughter on a creature: damage asks the save again, with advantage. The master rolls it.
func TestCreatureTarget_HideousLaughterAsksTheSaveAgain(t *testing.T) {
	t.Parallel()
	a, e, wolf := preyFight(t, wolfCreature, wolfCreature)
	a.mustAddEffect(t, e, laughterKey, []string{preyLabel}, a.rounds(t, 10, "Pensantus"))
	a.bitePronePrey(t, e, wolf)
	w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil {
		t.Fatalf("the master's windows = %v, want the save the damage asks", a.windows(t, a.master))
	}
	if mine := a.windowOf(t, a.bia, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); mine != nil {
		t.Errorf("the creature's player is asked a save the master rolls: %v", mine)
	}
	twenties := func(r *playv1.RollEffectSaveRequest) {
		r.Roll, r.SecondD20Face = &playv1.RollEffectSaveRequest_D20Face{D20Face: 20}, new(int32(20))
	}
	if _, err := a.rollEffectSave(t, a.bia, e, w.GetId(), twenties); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("the creature's player rolls its save: error = %v, want permission denied", err)
	}
	if _, err := a.rollEffectSave(t, a.master, e, w.GetId(), twenties); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	if got := byLabel(t, a.get(t, a.master), preyLabel).GetEffects(); len(got) != 0 {
		t.Errorf("effects = %v, want the laughter ended", got)
	}
}

// The undo of the damage takes back what the hit on a creature opened: the offer, the save and the hit points.
func TestCreatureTarget_UndoOfAHitOnACreature(t *testing.T) {
	t.Parallel()
	a, e, wolf := preyFight(t, wolfCreature, wolfCreature)
	a.mustAddEffect(t, e, laughterKey, []string{preyLabel}, a.rounds(t, 10, "Pensantus"))
	before, _, _ := a.hp(t, preyLabel)
	a.bitePronePrey(t, e, wolf)
	if len(a.creatureOffers(t)) != 1 || a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) == nil {
		t.Fatalf("the hit opened %v and %v, want the rider and the save", a.creatureOffers(t), a.windows(t, a.master))
	}
	if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	a.wantNoCreatureOffer(t)
	if w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); w != nil {
		t.Errorf("the save is still asked: %v", w)
	}
	if got, _, _ := a.hp(t, preyLabel); got != before {
		t.Errorf("hit points = %d, want %d", got, before)
	}
}
