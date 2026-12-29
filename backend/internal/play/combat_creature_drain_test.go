package play

import (
	"fmt"
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A life drain (SRD 5.1): a failed save lowers the hit point maximum by the damage taken. The app does not change the
// maximum: the master reads the number on the card, and on a reminder after the save fails (#1644). These tests need
// the database (MEURPG_TEST_DATABASE_URL).

// wantDrop checks the one offer says the maximum drops by the number.
func wantDrop(t *testing.T, what string, offers []*playv1.HitRiderOffer, lost int32) {
	t.Helper()
	want := fmt.Sprintf("máximo de pontos de vida cai %d,", lost)
	if len(offers) != 1 || !strings.Contains(offers[0].GetEffectTextPt(), want) {
		t.Fatalf("%s = %v, want one that says %q", what, offers, want)
	}
}

func TestALifeDrainLeavesTheMasterTheNumberOfTheMaximum(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		prey   string
		face   int
		failed bool
	}{
		"a failed save":  {wolfCreature, 1, true},
		"a passed save":  {wolfCreature, 20, false},
		"a resisted hit": {"monster:wight", 1, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, specter := preyFight(t, tc.prey, "monster:specter")
			before := byLabel(t, a.get(t, a.master), preyLabel).GetHitPointsCurrent()
			a.land(t, e, a.hitFor(t, a.master, e, specter, "basic:0", preyLabel).GetId())
			lost := before - byLabel(t, a.get(t, a.master), preyLabel).GetHitPointsCurrent()
			cards := a.creatureOffers(t)
			wantDrop(t, "the cards", cards, lost)
			a.h.roller.queue(tc.face)
			if _, err := a.useRider(t, a.master, e, cards[0].GetId(), playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY); err != nil {
				t.Fatalf("UseHitRider(apply) error = %v", err)
			}
			if got := a.get(t, a.bia).GetHitRiders(); len(got) != 0 {
				t.Errorf("the player reads the offers %v, want none", got)
			}
			if tc.failed {
				a.closeTheDrop(t, e, lost)
			} else if got := a.reminders(t); len(got) != 0 {
				t.Errorf("reminders after a passed save = %v, want none", got)
			}
		})
	}
}

// closeTheDrop checks the reminder a failed save left, closes it and checks that it is gone.
func (a *armed) closeTheDrop(t *testing.T, e *playv1.Encounter, lost int32) {
	t.Helper()
	left := a.reminders(t)
	wantDrop(t, "the reminders", left, lost)
	if _, err := a.useRider(t, a.master, e, left[0].GetId(), playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE); err != nil {
		t.Fatalf("close the reminder: %v", err)
	}
	if got := a.reminders(t); len(got) != 0 {
		t.Errorf("reminders after closing = %v, want none", got)
	}
}

// drainResistance is the casting party with Toren resisting necrotic damage by a table feat.
func drainResistance(t *testing.T) *armed {
	t.Helper()
	return newArmedWith(t, func(a *armed) {
		res, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
			CampaignId: a.campaignID,
			Body: &rulesv1.CreateTableEntryRequest_TableFeat{TableFeat: &rulesv1.TableFeat{
				NamePt: "Alma sombria", DescPt: []string{"Um talento da mesa."},
				Effects: []*rulesv1.TableEffect{{Type: "resistance", DamageTypes: []string{"damage-type:necrotic"}}},
			}},
		}))
		if err != nil {
			t.Fatalf("CreateTableEntry() error = %v", err)
		}
		a.toren = a.caio.heroSheet(t, a.campaignID, "Toren", &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8},
			RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: "class:fighter", Level: 5}},
			WeaponKeys: []string{battleaxe},
		})
		a.giveFeat(t, a.toren, res.Msg.GetEntry().GetKey()) // a player puts no feat on a sheet
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 16, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}, []string{rapier}, nil)
	})
}

// The card says what landed on a character: the whole damage when the master leaves the resistance out, the half when
// it stays.
func TestALifeDrainSaysWhatLandedOnACharacterThatResists(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		drop bool
		lost int32
	}{
		"the resistance left out": {true, 10},
		"the resistance kept":     {false, 5},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, specter := creatureFightOf(t, drainResistance(t), true, "monster:specter", false)
			e = a.passTo(t, e, specter)
			id := a.hitFor(t, a.master, e, specter, "basic:0", "Toren").GetId()
			dmg := a.mustDamage(t, a.master, e, id, typedDamage(10)).GetPendingDamage()
			if len(dmg.GetSteps()) != 1 {
				t.Fatalf("steps = %v, want the resistance", dmg.GetSteps())
			}
			req := &playv1.ApplyPendingDamageRequest{CampaignId: a.campaignID, EncounterId: e.GetId(), PendingDamageId: id, IdempotencyKey: newKey()}
			if tc.drop {
				req.IgnoreModifiers = dmg.GetSteps()[0].GetSourceKeys()
			}
			if _, err := a.master.combat.ApplyPendingDamage(t.Context(), connect.NewRequest(req)); err != nil {
				t.Fatalf("ApplyPendingDamage() error = %v", err)
			}
			wantDrop(t, "the cards", a.creatureOffers(t), tc.lost)
		})
	}
}

// The drain's reminder stays until the master dismisses it, past the end of the round; a reminder of another attack
// goes with its round, as before.
func TestALifeDrainReminderOutlastsItsRound(t *testing.T) {
	t.Parallel()
	a, e, specter := preyFight(t, wolfCreature, "monster:specter")
	a.land(t, e, a.hitFor(t, a.master, e, specter, "basic:0", preyLabel).GetId())
	a.h.roller.queue(1)
	if _, err := a.useRider(t, a.master, e, a.creatureOffers(t)[0].GetId(), playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY); err != nil {
		t.Fatalf("UseHitRider(apply) error = %v", err)
	}
	a.passToNextRound(t)
	left := a.reminders(t)
	if len(left) != 1 {
		t.Fatalf("reminders in the next round = %v, want the drain's", left)
	}
	if _, err := a.useRider(t, a.master, e, left[0].GetId(), playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE); err != nil {
		t.Fatalf("dismiss the reminder in the next round: %v", err)
	}
	if got := a.reminders(t); len(got) != 0 {
		t.Errorf("reminders after dismissing = %v, want none", got)
	}
}

func TestAShadowsReminderGoesWithItsRound(t *testing.T) {
	t.Parallel()
	a, e, shadow := creatureFight(t, true, "monster:shadow", false)
	a.landCreatureHit(t, e, shadow)
	if got := a.reminders(t); len(got) != 1 {
		t.Fatalf("reminders = %v, want the shadow's", got)
	}
	a.passToNextRound(t)
	if got := a.reminders(t); len(got) != 0 {
		t.Errorf("reminders in the next round = %v, want none", got)
	}
}
