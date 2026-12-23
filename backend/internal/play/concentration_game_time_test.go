package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Game time that moves outside a combat takes the time of a live concentration with it (SRD 5.1, "Duration"). These
// tests need the database.

// ritualFinished has Pensantus cast Alarm as a ritual (11 minutes) and the master finish it: game time moves on.
func (a *armed) ritualFinished(t *testing.T) {
	t.Helper()
	cast := a.mustCastOut(t, a.ana, a.pens, alarmKey, nil, true, nil).GetCast()
	if _, err := a.finish(t, a.master, cast.GetId()); err != nil {
		t.Fatalf("ConfirmCastTimePassed() error = %v", err)
	}
}

// wantCastOver checks the cast ended with the concentration and left nothing on Toren.
func (a *armed) wantCastOver(t *testing.T, id string) {
	t.Helper()
	c := a.castByID(t, a.master, id)
	if c.GetStatus() != playv1.OutsideCastStatus_OUTSIDE_CAST_STATUS_ENDED || c.GetEndReason() != playv1.OutsideCastEnd_OUTSIDE_CAST_END_CONCENTRATION {
		t.Errorf("the cast = %v, want ended with the concentration", c)
	}
	if n := a.effectRows(t, a.toren.GetId(), blessKey); n != 0 {
		t.Errorf("Toren has %d Bless effects, want none", n)
	}
}

func (a *armed) wantFreeInNextCombat(t *testing.T) {
	t.Helper()
	a.closeFight(t)
	if got := byLabel(t, a.get(t, a.master), "Brisa").GetConcentrationSpell(); got != "" {
		t.Errorf("in the next combat Brisa concentrates on %q, want nothing", got)
	}
}

func TestGameTimeOutsideEndsAConcentrationThatRanOut(t *testing.T) {
	t.Parallel()
	casts := map[string]func(t *testing.T, a *armed) string{
		"left by a combat": func(t *testing.T, a *armed) string {
			t.Helper()
			e := a.passTo(t, a.closeFight(t), "Brisa")
			a.mustCast(t, a.bia, e, "Brisa", blessKey, slotOfLevel(1), a.at(t, "Toren"), noCastRoll)
			a.endCombat(t, e)
			return a.oneActive(t, a.master, blessKey).GetId()
		},
		"made outside": func(t *testing.T, a *armed) string {
			t.Helper()
			return a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren}).GetCast().GetId()
		},
	}
	moves := map[string]func(t *testing.T, a *armed){
		"the master's time": func(t *testing.T, a *armed) {
			t.Helper()
			a.advanceGameTime(t, 600)
		},
		"a long casting's time": func(t *testing.T, a *armed) {
			t.Helper()
			a.ritualFinished(t)
		},
	}
	for cName, cast := range casts {
		for mName, move := range moves {
			t.Run(cName+", "+mName, func(t *testing.T) {
				t.Parallel()
				a := newCastingParty(t)
				id := cast(t, a)
				move(t, a)
				a.wantCastOver(t, id)
				res := a.adjustVitals(t, a.bri, hpIs(a.vitals(t, a.bri).GetHitPointsCurrent()-3))
				if res.GetConcentrationDc() != 0 || res.GetConcentrationCastId() != "" {
					t.Errorf("hit points lost: DC %d on cast %q, want none", res.GetConcentrationDc(), res.GetConcentrationCastId())
				}
				a.wantFreeInNextCombat(t)
			})
		}
	}
}

func TestGameTimeOutsideTakesAConcentrationInParts(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	id := a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren}).GetCast().GetId()
	for _, left := range []int32{36, 12} {
		a.advanceGameTime(t, 24)
		if got := a.oneActive(t, a.master, blessKey).GetDurationSeconds(); got != left {
			t.Errorf("Bless has %d seconds left, want %d", got, left)
		}
	}
	a.advanceGameTime(t, 12)
	a.wantCastOver(t, id)
}

func TestARestShorterThanTheSpellTakesItsTimeFromTheConcentration(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	id := a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren}).GetCast().GetId()
	a.execSQL(t, `UPDATE spell_casts SET duration_seconds = 5400 WHERE id = $1`, id)
	rest := func() {
		t.Helper()
		if _, err := a.master.resource.TakeRest(t.Context(), connect.NewRequest(&playv1.TakeRestRequest{CampaignId: a.campaignID, Kind: playv1.RestKind_REST_KIND_SHORT, IdempotencyKey: newKey()})); err != nil {
			t.Fatalf("TakeRest(short) error = %v", err)
		}
	}
	rest()
	if got := a.oneActive(t, a.master, blessKey).GetDurationSeconds(); got != 1800 {
		t.Errorf("Bless has %d seconds left after a short rest, want 1800", got)
	}
	rest()
	if c := a.castByID(t, a.master, id); c.GetStatus() != playv1.OutsideCastStatus_OUTSIDE_CAST_STATUS_ENDED {
		t.Errorf("Bless after the rest that covers it = %v, want ended", c)
	}
}

func TestGameTimeOutsideLeavesAConcentrationWithNoTime(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	id := a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren}).GetCast().GetId()
	a.execSQL(t, `UPDATE spell_casts SET duration_seconds = NULL WHERE id = $1`, id)
	a.advanceGameTime(t, 3600)
	if got := a.oneActive(t, a.master, blessKey); got.GetDurationSeconds() != 0 {
		t.Errorf("the spell with no time has %d seconds, want none", got.GetDurationSeconds())
	}
}

// A combat still being set up counts no rounds: game time moves the concentration its combatants carry.
func TestGameTimeInACombatSetupEndsTheCarriedConcentration(t *testing.T) {
	t.Parallel()
	moves := map[string]func(t *testing.T, a *armed){
		"the master's time": func(t *testing.T, a *armed) {
			t.Helper()
			a.advanceGameTime(t, 600)
		},
		"a long rest": func(t *testing.T, a *armed) {
			t.Helper()
			if err := a.rpcLongRest(t); err != nil {
				t.Fatalf("TakeRest(long) error = %v", err)
			}
		},
	}
	for name, move := range moves {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newCastingParty(t)
			id := a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren}).GetCast().GetId()
			a.start(t, plan{
				npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
				players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}, setup: true,
			})
			move(t, a)
			if c := a.castByID(t, a.master, id); c.GetStatus() != playv1.OutsideCastStatus_OUTSIDE_CAST_STATUS_ENDED {
				t.Errorf("the cast = %v, want ended", c)
			}
			if got := byLabel(t, a.get(t, a.master), "Brisa").GetConcentrationSpell(); got != "" {
				t.Errorf("Brisa concentrates on %q in the combat, want nothing", got)
			}
		})
	}
}

// keptWolves casts Conjure Animals in a combat and ends it: the two wolves stay with the caster.
func keptWolves(t *testing.T) *armed {
	t.Helper()
	a := newBarkSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	if _, err := a.summonWolves(t, a.bia, e, 11); err != nil {
		t.Fatalf("CastSpell(Conjure Animals) error = %v", err)
	}
	a.endCombat(t, e)
	if n := len(a.mustCreatures(t, a.bia, a.bri)); n != 2 {
		t.Fatalf("after the combat Sálvia has %d creatures, want the 2 wolves", n)
	}
	return a
}

// advanceFor is an AdvanceGameTime of an hour with one key, which the hint rig repeats.
func (a *armed) advanceFor(t *testing.T) (call, other func() error) {
	t.Helper()
	key := newKey()
	advance := func(seconds int32) func() error {
		return func() error {
			_, err := a.master.lasting.AdvanceGameTime(t.Context(), connect.NewRequest(&playv1.AdvanceGameTimeRequest{CampaignId: a.campaignID, IdempotencyKey: key, Seconds: seconds}))
			return err
		}
	}
	return advance(3600), advance(3601)
}

func TestGameTimeOutsideDismissesTheSummonAndTellsItsOwner(t *testing.T) {
	t.Parallel()
	for name, repeat := range map[string]func(g *hintRig, call, other func() error){
		"the same key again": func(g *hintRig, call, other func() error) {
			first := g.first(call, true)
			if !slices.Contains(first["Bia"], kCreaturesChanged) {
				g.t.Errorf("the owner heard %v, want creatures_changed", first["Bia"])
			}
			g.replay(call, first)
			g.refused(other)
		},
		"every send lost": func(g *hintRig, call, _ func() error) { g.lost(call) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := keptWolves(t)
			g := newHintRig(t, a.h, a.campaignID, a.master, map[string]*user{"Caio": a.caio, "Ana": a.ana, "Bia": a.bia})
			call, other := a.advanceFor(t)
			repeat(g, call, other)
			if n := len(a.mustCreatures(t, a.bia, a.bri)); n != 0 {
				t.Errorf("Sálvia still has %d creatures, want none", n)
			}
			if all := a.activeCasts(t, a.master); len(all) != 0 {
				t.Errorf("running casts = %v, want none", all)
			}
		})
	}
}
