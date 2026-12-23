package play

import (
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// A trap's damage outside a combat asks the Constitution save of a concentration, over the whole blow (SRD 5.1,
// "Concentration"), and a druid that falls unconscious is itself again whatever did it (SRD 5.1, Wild Shape). These need
// the database.

// waitingTrapDamage is a trap damage of amount points on who in the open session, waiting for the master.
func waitingTrapDamage(t *testing.T, a *armed, who *charactersv1.Character, amount int32) string {
	t.Helper()
	session := a.master.liveSession(t, a.campaignID).GetGameSession()
	d, err := a.h.svc.queries.InsertTrapDamage(t.Context(), playdb.InsertTrapDamageParams{
		GameSessionID: session.GetId(), TrapPointID: uuid.New().String(), FireID: uuid.New().String(), CharacterID: who.GetId(),
		DiceCount: 0, DiceSides: 0, DiceBonus: amount, DamageType: "damage-type:piercing", Faces: []int32{}, RollTotal: amount, Amount: amount, CreatedAt: time.Now(),
	})
	if err != nil {
		t.Fatalf("InsertTrapDamage() error = %v", err)
	}
	return d.ID
}

// applyTrap applies a waiting trap damage as the master, under the key.
func applyTrap(t *testing.T, a *armed, id, key string) *playv1.ApplyTrapDamageResponse {
	t.Helper()
	res, err := a.master.play.ApplyTrapDamage(t.Context(), connect.NewRequest(&playv1.ApplyTrapDamageRequest{CampaignId: a.campaignID, TrapDamageId: id, IdempotencyKey: key}))
	if err != nil {
		t.Fatalf("ApplyTrapDamage() error = %v", err)
	}
	return res.Msg
}

// barkedDruid is Sálvia concentrating on Barkskin outside a combat, with the id of the cast.
func barkedDruid(t *testing.T) (*armed, string) {
	t.Helper()
	a := newBarkSummoners(t)
	cast := a.mustCastOut(t, a.bia, a.bri, barkskinKey, slotOfLevel(2), false, []*charactersv1.Character{a.bri}).GetCast()
	return a, cast.GetId()
}

func TestATrapOutsideACombatRemindsTheConcentrationOfTheBeast(t *testing.T) {
	t.Parallel()
	a, cast := barkedDruid(t)
	a.mustAssume(t, a.bia, a.bri, wolfKey)
	id, key := waitingTrapDamage(t, a, a.bri, 6), newKey()
	res := applyTrap(t, a, id, key)
	if res.GetConcentrationDc() != 10 || res.GetConcentrationCastId() != cast {
		t.Errorf("6 damage to the wolf: DC %d on cast %q, want DC 10 on %q", res.GetConcentrationDc(), res.GetConcentrationCastId(), cast)
	}
	if again := applyTrap(t, a, id, key); again.GetConcentrationDc() != 10 || again.GetConcentrationCastId() != cast {
		t.Errorf("the retry answers %v, want the same DC 10 on %q, as the retry of a correction does", again, cast)
	}
}

func TestATrapOutsideACombatRemindsTheConcentrationInTheCastersOwnShape(t *testing.T) {
	t.Parallel()
	a, cast := barkedDruid(t)
	if res := applyTrap(t, a, waitingTrapDamage(t, a, a.bri, 24), newKey()); res.GetConcentrationDc() != 12 || res.GetConcentrationCastId() != cast {
		t.Errorf("24 damage: DC %d on cast %q, want DC 12 on %q", res.GetConcentrationDc(), res.GetConcentrationCastId(), cast)
	}
}

func TestATrapsDamageThatTemporaryHitPointsAbsorbCountsForTheConcentration(t *testing.T) {
	t.Parallel()
	a, _ := barkedDruid(t)
	a.correct(t, a.bri, func(r *playv1.AdjustCharacterVitalsRequest) { r.HitPointsTemporary = new(int32(10)) })
	if res := applyTrap(t, a, waitingTrapDamage(t, a, a.bri, 30), newKey()); res.GetConcentrationDc() != 15 {
		t.Errorf("30 damage, 10 of it on temporary hit points: DC %d, want 15", res.GetConcentrationDc())
	}
}

func TestATrapOutsideACombatThatDropsTheCasterEndsTheConcentration(t *testing.T) {
	t.Parallel()
	a, cast := barkedDruid(t)
	res := applyTrap(t, a, waitingTrapDamage(t, a, a.bri, 1000), newKey())
	if res.GetConcentrationDc() != 0 || res.GetConcentrationCastId() != cast {
		t.Errorf("0 hit points: DC %d on cast %q, want no DC on %q", res.GetConcentrationDc(), res.GetConcentrationCastId(), cast)
	}
	if c := a.castByID(t, a.master, cast); c.GetStatus() != playv1.OutsideCastStatus_OUTSIDE_CAST_STATUS_ENDED || c.GetEndReason() != playv1.OutsideCastEnd_OUTSIDE_CAST_END_CONCENTRATION {
		t.Errorf("Barkskin after 0 hit points = %v, want ended by concentration", c)
	}
}

func TestAHealAndACorrectionUpwardsAskNoConcentrationSave(t *testing.T) {
	t.Parallel()
	a, _ := barkedDruid(t)
	a.mustAssume(t, a.bia, a.bri, wolfKey)
	a.correct(t, a.bri, func(r *playv1.AdjustCharacterVitalsRequest) { r.WildShapeHitPointsCurrent = new(int32(3)) })
	up := a.adjustVitals(t, a.bri, func(r *playv1.AdjustCharacterVitalsRequest) {
		r.WildShapeHitPointsCurrent, r.HitPointsTemporary = new(int32(11)), new(int32(20))
	})
	if up.GetConcentrationDc() != 0 || up.GetConcentrationCastId() != "" {
		t.Errorf("a correction upwards answers %v, want no DC", up)
	}
}

// unconsciousRoad makes what gives Toren the Unconscious condition in a combat, and returns the action that does it: it is
// made before the combat begins.
type unconsciousRoad func(t *testing.T, r *trapRig) (apply func())

var unconsciousRoads = map[string]unconsciousRoad{
	"the master's list": func(t *testing.T, r *trapRig) func() {
		t.Helper()
		return func() { r.setConditions(t, r.get(t, r.master), "Toren", unconsciousC) }
	},
	"a trap": trapOfSleepingGas,
	"Sleep": func(t *testing.T, r *trapRig) func() {
		t.Helper()
		return func() {
			e := r.passTo(t, r.get(t, r.master), "Pensantus")
			r.h.roller.queue(8, 8, 8, 8, 8)
			r.mustCast(t, r.ana, e, "Pensantus", sleepSpell, slotOfLevel(1), r.at(t, "Toren"), poolInApp)
		}
	},
}

func trapOfSleepingGas(t *testing.T, r *trapRig) func() {
	t.Helper()
	p := r.trap(t, "Gás", 20, 12, manualTrap, func(s *mapsv1.TrapSpec) {
		s.Effect = &rulesv1.TrapEffect{Conditions: []*rulesv1.TrapCondition{{ConditionKey: unconsciousC}}}
	})
	return func() {
		t.Helper()
		if _, err := r.fireRaw(t, p, func(q *playv1.FireTrapRequest) { q.TargetIds = []string{r.id(t, "Toren")} }); err != nil {
			t.Fatalf("FireTrap() error = %v", err)
		}
	}
}

// druidRig is the trap rig with Toren as a level 3 druid.
func druidRig(t *testing.T) *trapRig {
	t.Helper()
	return newTrapRigOn(t, newCaveOf(t, 5, []string{sleepSpell}, func(a *armed) *charactersv1.Character {
		return a.caio.caster(t, a.campaignID, "Toren", "class:druid", "race:human", 3, abilities(12, 12, 14, 16, 10), nil, nil, nil, []string{moonbeamKey})
	}))
}

// formClockRows counts the rows of a form's clock, in a combat and outside one.
func formClockRows(t *testing.T, a *armed) int {
	t.Helper()
	var n int
	if err := a.h.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM combatant_states WHERE source_key = 'effect:wild-shape')
		+ (SELECT count(*) FROM character_effects WHERE source_key = 'effect:wild-shape')`).Scan(&n); err != nil {
		t.Fatalf("count the form's clocks: %v", err)
	}
	return n
}

func TestAnUnconsciousEffectInACombatEndsTheForm(t *testing.T) {
	t.Parallel()
	r := druidRig(t)
	r.fight(t)
	r.mustAssume(t, r.caio, r.toren, wolfKey)
	if _, err := r.addEffect(t, r.get(t, r.master), unconsciousC, []string{"Toren"}, nil); err != nil {
		t.Fatalf("AddLastingEffect() error = %v", err)
	}
	if w := r.vitals(t, r.toren).GetWildShape(); w != nil {
		t.Errorf("the unconscious druid is still in the form %v, want his own shape", w)
	}
	if n := r.armed.eventCount(t, eventWildShapeEnded); n != 1 {
		t.Errorf("wild_shape_ended events = %d, want 1", n)
	}
	if n := formClockRows(t, r.armed); n != 0 {
		t.Errorf("form clock rows = %d, want none", n)
	}
}

// The undo of the action that made a shaped druid unconscious takes the condition away and gives back neither the form
// nor its clock, on every road that has an undo.
func TestUndoOfAnUnconsciousnessThatEndedTheFormGivesNoFormBack(t *testing.T) {
	t.Parallel()
	for name, road := range unconsciousRoads {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkUnconsciousUndo(t, name, road)
		})
	}
}

func checkUnconsciousUndo(t *testing.T, name string, road unconsciousRoad) {
	t.Helper()
	r := druidRig(t)
	apply := road(t, r)
	r.fight(t)
	r.mustAssume(t, r.caio, r.toren, wolfKey)
	own := r.vitals(t, r.toren).GetHitPointsCurrent()
	if n := formClockRows(t, r.armed); n != 1 {
		t.Fatalf("form clock rows in the form = %d, want 1", n)
	}
	apply()
	if w := r.vitals(t, r.toren).GetWildShape(); w != nil || !hasCondition(r.get(t, r.master), t, "Toren", unconsciousC) {
		t.Fatalf("after %s: form %v, want Toren unconscious in his own shape", name, w)
	}
	if n := r.armed.eventCount(t, eventWildShapeEnded); n != 1 {
		t.Errorf("wild_shape_ended events = %d, want 1", n)
	}
	r.armed.undoLast(t, r.get(t, r.master))
	view, v := r.get(t, r.master), r.vitals(t, r.toren)
	asleep, speed := hasCondition(view, t, "Toren", unconsciousC), byLabel(t, view, "Toren").GetSpeedFt()
	if asleep || v.GetWildShape() != nil || v.GetHitPointsCurrent() != own || speed != 30 {
		t.Errorf("after the undo of %s: unconscious %v, form %v, %d PV, %d ft; want awake, in his own shape, %d PV and 30 ft",
			name, asleep, v.GetWildShape(), v.GetHitPointsCurrent(), speed, own)
	}
	if n := formClockRows(t, r.armed); n != 0 {
		t.Errorf("form clock rows after the undo of %s = %d, want none", name, n)
	}
	r.endCombat(t, view)
	if n := formClockRows(t, r.armed); n != 0 {
		t.Errorf("form clock rows after the combat of %s = %d, want none", name, n)
	}
}

// A druid that cannot act takes no form, outside a combat as in one (SRD 5.1, Wild Shape takes an action).
func TestAnIncapacitatedDruidTakesNoFormOutsideACombat(t *testing.T) {
	t.Parallel()
	for _, condition := range []string{unconsciousC, "condition:paralyzed", "condition:stunned", "condition:incapacitated"} {
		t.Run(condition, func(t *testing.T) {
			t.Parallel()
			s := newShapers(t)
			s.rpcGive(t, condition, s.bri)
			_, err := s.assume(t, s.bia, s.bri, wolfKey)
			want := blockedCannotAct
			if condition == unconsciousC {
				want = blockedDown
			}
			wantEncounterBlocked(t, err, want)
			if w := s.vitals(t, s.bri).GetWildShape(); w != nil {
				t.Errorf("the refused druid is in the form %v, want her own shape", w)
			}
		})
	}
}

func TestADruidAtZeroHitPointsTakesNoFormOutsideACombat(t *testing.T) {
	t.Parallel()
	s := newShapers(t)
	s.correct(t, s.bri, func(r *playv1.AdjustCharacterVitalsRequest) { r.HitPointsCurrent = new(int32(0)) })
	_, err := s.assume(t, s.bia, s.bri, wolfKey)
	wantEncounterBlocked(t, err, blockedDown)
}

func TestAProneDruidTakesAFormOutsideACombat(t *testing.T) {
	t.Parallel()
	s := newShapers(t)
	s.rpcGive(t, "condition:prone", s.bri)
	s.mustAssume(t, s.bia, s.bri, wolfKey)
}

func TestAStunnedDruidTakesNoFormInACombat(t *testing.T) {
	t.Parallel()
	r := druidRig(t)
	r.fight(t)
	r.setConditions(t, r.get(t, r.master), "Toren", "condition:stunned")
	_, err := r.assume(t, r.caio, r.toren, wolfKey)
	wantEncounterBlocked(t, err, blockedCannotAct)
}

// "Permanecer na forma" takes no action: only 0 hit points and Unconscious refuse it.
func TestAStunnedDruidStaysInHerForm(t *testing.T) {
	t.Parallel()
	for _, condition := range []string{"condition:paralyzed", "condition:stunned"} {
		t.Run(condition, func(t *testing.T) {
			t.Parallel()
			s := newShapers(t)
			s.mustAssume(t, s.bia, s.bri, wolfKey)
			s.rpcGive(t, condition, s.bri)
			if _, err := s.bia.play.AssumeWildShape(t.Context(), connect.NewRequest(&playv1.AssumeWildShapeRequest{
				CampaignId: s.campaignID, CharacterId: s.bri.GetId(), BeastKey: wolfKey, IdempotencyKey: newKey(), Stay: true,
			})); err != nil {
				t.Fatalf("AssumeWildShape(stay) error = %v", err)
			}
		})
	}
}

// Outside a combat a player's refusal counts only the effects the player reads; the master's counts all.
func TestAHiddenStunningEffectDoesNotRefuseThePlayersForm(t *testing.T) {
	t.Parallel()
	hidden := func(r *playv1.AddCharacterEffectRequest) { r.PlayerVisible = new(false) }
	form := func(give bool) *playv1.CharacterVitals {
		s := newShapers(t)
		if give {
			s.rpcGive(t, "condition:stunned", s.bri, hidden)
		}
		v := proto.Clone(s.mustAssume(t, s.bia, s.bri, wolfKey).GetVitals()).(*playv1.CharacterVitals)
		v.CharacterId, v.PlayerUserId, v.UpdatedAt = "", "", nil // another campaign's
		return v
	}
	if with, without := form(true), form(false); !proto.Equal(with, without) {
		t.Errorf("the player's answer with a hidden effect = %v, without it %v", with, without)
	}
	s := newShapers(t)
	s.rpcGive(t, "condition:stunned", s.bri, hidden)
	_, err := s.assume(t, s.master, s.bri, wolfKey)
	wantEncounterBlocked(t, err, blockedCannotAct)
}

// A trap's damage is applied after the session ended: it asks the save and ends the concentration as in one.
func TestATrapsDamageWithNoOpenSessionAsksAndEndsTheConcentration(t *testing.T) {
	t.Parallel()
	a, cast := barkedDruid(t)
	small, big := waitingTrapDamage(t, a, a.bri, 6), waitingTrapDamage(t, a, a.bri, 1000)
	a.master.end(t, a.master.liveSession(t, a.campaignID).GetGameSession())
	if res := applyTrap(t, a, small, newKey()); res.GetConcentrationDc() != 10 || res.GetConcentrationCastId() != cast {
		t.Errorf("6 damage: DC %d on cast %q, want DC 10 on %q", res.GetConcentrationDc(), res.GetConcentrationCastId(), cast)
	}
	if res := applyTrap(t, a, big, newKey()); res.GetConcentrationDc() != 0 || res.GetConcentrationCastId() != cast {
		t.Errorf("0 hit points: DC %d on cast %q, want no DC on %q", res.GetConcentrationDc(), res.GetConcentrationCastId(), cast)
	}
	var status string
	if err := a.h.pool.QueryRow(t.Context(), `SELECT status FROM spell_casts WHERE id = $1`, cast).Scan(&status); err != nil || status != castEnded {
		t.Errorf("Barkskin after 0 hit points = %q, %v; want %q", status, err, castEnded)
	}
}

// The owner of creatures a concentration lost at 0 hit points sends away outside a combat hears creatures_changed.
func TestCreaturesDismissedAtZeroOutsideACombatTellTheirOwner(t *testing.T) {
	t.Parallel()
	roads := map[string]func(t *testing.T, a *armed) func() error{
		"a trap": func(t *testing.T, a *armed) func() error {
			t.Helper()
			id, key := waitingTrapDamage(t, a, a.bri, 1000), newKey()
			return func() error {
				_, err := a.master.play.ApplyTrapDamage(t.Context(), connect.NewRequest(&playv1.ApplyTrapDamageRequest{CampaignId: a.campaignID, TrapDamageId: id, IdempotencyKey: key}))
				return err
			}
		},
		"a correction": func(t *testing.T, a *armed) func() error {
			t.Helper()
			revision, key := a.master.revisionOf(t, a.campaignID, a.bri.GetId()), newKey()
			return func() error {
				_, err := a.master.play.AdjustCharacterVitals(t.Context(), connect.NewRequest(&playv1.AdjustCharacterVitalsRequest{
					CampaignId: a.campaignID, CharacterId: a.bri.GetId(), IdempotencyKey: key, ExpectedRevision: revision, HitPointsCurrent: new(int32(0)),
				}))
				return err
			}
		},
	}
	for name, road := range roads {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, _ := barkedDruid(t)
			a.mustCastSummon(t, a.bia, a.bri, conjureAnimals, slotOfLevel(3), 1, []string{direWolf, direWolf})
			if n := len(a.mustCreatures(t, a.bia, a.bri)); n != 2 {
				t.Fatalf("setup: creatures = %d, want 2", n)
			}
			call := road(t, a)
			g := newHintRig(t, a.h, a.campaignID, a.master, map[string]*user{"Ana": a.ana, "Bia": a.bia})
			heard := g.first(call, true)
			if n := len(a.mustCreatures(t, a.bia, a.bri)); n != 0 {
				t.Errorf("creatures = %d after 0 hit points, want none", n)
			}
			for who, want := range map[string]bool{"master": true, "Bia": true, "Ana": false} {
				if got := slices.Contains(heard[who], kCreaturesChanged); got != want {
					t.Errorf("%s heard %v: creatures_changed %v, want %v", who, heard[who], got, want)
				}
			}
			wantRetryTellsCreatures(t, g, call)
		})
	}
}

// wantRetryTellsCreatures repeats the write: the first call may have died before it told anyone, so the retry tells the owner and
// the master creatures_changed again.
func wantRetryTellsCreatures(t *testing.T, g *hintRig, call func() error) {
	t.Helper()
	again := kindsOf(g.replayAll(call))
	for _, who := range []string{"master", "Bia"} {
		if !slices.Contains(again[who], kCreaturesChanged) {
			t.Errorf("%s heard %v on the retry, want creatures_changed", who, again[who])
		}
	}
}
