package play

import (
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The caster of an effect that is in the fight before it comes in (SRD 5.1, "Duration", Concentration). These tests need
// the database.

// blessedParty is a casting party where Brisa cast Bless on Toren and Pensantus outside combat.
func blessedParty(t *testing.T) *armed {
	t.Helper()
	a := newCastingParty(t)
	a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren, a.pens})
	return a
}

// combatRows is how many effects of the key the combat holds.
func (a *armed) combatRows(t *testing.T, key string) (n int) {
	t.Helper()
	if err := a.h.pool.QueryRow(t.Context(), `SELECT count(*) FROM combatant_states WHERE source_key = $1`, key).Scan(&n); err != nil {
		t.Fatalf("count the effects in the combat: %v", err)
	}
	return n
}

// wantSource fails unless the combat holds n effects of the key, all with the combatant as their source ("": none).
func (a *armed) wantSource(t *testing.T, when, key, label string, n int) {
	t.Helper()
	want := ""
	if label != "" {
		want = a.id(t, label)
	}
	var total, ok int
	if err := a.h.pool.QueryRow(t.Context(),
		`SELECT count(*), count(*) FILTER (WHERE COALESCE(source_id::TEXT, '') = $2) FROM combatant_states WHERE source_key = $1`,
		key, want).Scan(&total, &ok); err != nil {
		t.Fatalf("read the sources: %v", err)
	}
	if total != n || ok != n {
		t.Errorf("%s: %d effects of %s, %d sourced by %q; want %d and %d", when, total, key, ok, label, n, n)
	}
}

// clockOf is the clock of the effects of the key, one line per target.
func (a *armed) clockOf(t *testing.T, key string) (out string) {
	t.Helper()
	if err := a.h.pool.QueryRow(t.Context(), `
		SELECT COALESCE(string_agg(combatant_id::TEXT || ' ' || COALESCE(ends_round::TEXT, '-') || ' '
			|| COALESCE(ends_combatant_id::TEXT, '-') || ' ' || COALESCE(ends_phase, '-'), ',' ORDER BY combatant_id), '')
		FROM combatant_states WHERE source_key = $1`, key).Scan(&out); err != nil {
		t.Fatalf("read the clock: %v", err)
	}
	return out
}

// endBlessing ends Brisa's concentration, by damage that takes her to 0 hit points or by the master's hand.
func (a *armed) endBlessing(t *testing.T, e *playv1.Encounter, byDamage bool) {
	t.Helper()
	if !byDamage {
		a.endConcentration(t, e, "Brisa")
		return
	}
	if _, err := a.adjustHP(t, e, "Brisa", damageHP(200)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
}

func TestACasterWhoComesInEndsItsBlessOnEveryTarget(t *testing.T) {
	t.Parallel()
	for name, byDamage := range map[string]bool{"by damage": true, "by hand": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := blessedParty(t)
			e := a.lateParty(t)
			a.wantSource(t, "with the cleric out", blessKey, "", 2)
			clock := a.clockOf(t, blessKey)
			e = a.mustJoinLate(t, e, a.bri)
			a.wantSource(t, "after the cleric comes in", blessKey, "Brisa", 2)
			if got := a.clockOf(t, blessKey); got != clock {
				t.Errorf("the clock after the entry = %s, want %s", got, clock)
			}
			a.endBlessing(t, e, byDamage)
			if n := a.combatRows(t, blessKey); n != 0 {
				t.Errorf("%d Bless effects after the concentration ended, want none", n)
			}
		})
	}
}

func TestACasterWhoComesInAgainAfterTheUndoEndsItsBless(t *testing.T) {
	t.Parallel()
	a := blessedParty(t)
	e := a.lateParty(t)
	clock := a.clockOf(t, blessKey)
	a.undoLast(t, a.mustJoinLate(t, e, a.bri))
	a.wantSource(t, "after the undo of the entry", blessKey, "", 2)
	if got := a.clockOf(t, blessKey); got != clock {
		t.Errorf("the clock after the undo = %s, want %s", got, clock)
	}
	e = a.mustJoinLate(t, e, a.bri)
	a.wantSource(t, "after the second entry", blessKey, "Brisa", 2)
	a.endBlessing(t, e, false)
	if n := a.combatRows(t, blessKey); n != 0 {
		t.Errorf("%d Bless effects after the concentration ended, want none", n)
	}
}

func TestACasterListedLastIsTheSourceFromTheStart(t *testing.T) {
	t.Parallel()
	a := blessedParty(t)
	a.lateFight(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{1},
		players: map[string]int32{"Toren": 18, "Pensantus": 3, "Brisa": 2},
	})
	a.wantSource(t, "at the start", blessKey, "Brisa", 2)
}

// npcCaster is a casting party whose NPC of the class cast the spells on Toren outside combat.
func npcCaster(t *testing.T, class, subclass string, spells ...string) (*armed, *charactersv1.Character) {
	t.Helper()
	a := newCastingParty(t)
	res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_BOSS, Name: "Acolyte",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 12, Constitution: 12, Intelligence: 10, Wisdom: 16, Charisma: 8},
			RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{classLevel(class, 3, subclass)},
			PreparedSpellKeys: spells,
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(Acolyte) error = %v", err)
	}
	npc := res.Msg.GetCharacter()
	for _, spell := range spells {
		level := int32(1)
		if spell == barkskinKey {
			level = 2
		}
		a.mustCastOut(t, a.master, npc, spell, slotOfLevel(level), false, []*charactersv1.Character{a.toren})
	}
	return a, npc
}

func TestASpellWithoutConcentrationStaysWhenTheConcentrationEnds(t *testing.T) {
	t.Parallel()
	a, npc := npcCaster(t, "class:druid", "", longstriderKey, barkskinKey)
	e := a.lateParty(t)
	e = a.mustJoinLate(t, e, npc)
	a.wantSource(t, "Longstrider after the entry", longstriderKey, "Acolyte", 1)
	a.wantSource(t, "Barkskin after the entry", barkskinKey, "Acolyte", 1)
	a.endConcentration(t, e, "Acolyte")
	if n := a.combatRows(t, barkskinKey); n != 0 {
		t.Errorf("%d Barkskin effects after the concentration ended, want none", n)
	}
	if n := a.combatRows(t, longstriderKey); n != 1 {
		t.Errorf("%d Longstrider effects after the concentration ended, want 1", n)
	}
}

func TestASecondCopyOfAnNPCIsNotTheSource(t *testing.T) {
	t.Parallel()
	a, npc := npcCaster(t, "class:cleric", "subclass:life", blessKey)
	e := a.lateParty(t)
	a.mustJoinLate(t, e, npc)
	a.wantSource(t, "after the first copy", blessKey, "Acolyte", 1)
	clock := a.clockOf(t, blessKey)
	a.mustJoinLate(t, e, npc)
	a.wantSource(t, "after the second copy", blessKey, "Acolyte", 1)
	if got := a.clockOf(t, blessKey); got != clock {
		t.Errorf("the clock after the second copy = %s, want %s", got, clock)
	}
}

// removeFromSetup is RemoveCombatant, as the master.
func (a *armed) removeFromSetup(t *testing.T, e *playv1.Encounter, label string) {
	t.Helper()
	if _, err := a.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, label), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant(%s) error = %v", label, err)
	}
}

func TestRemovingTheCasterInSetupKeepsItsSpellOnTheOthers(t *testing.T) {
	t.Parallel()
	a := blessedParty(t)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{1},
		players:  map[string]int32{"Toren": 18, "Pensantus": 3, "Brisa": 2},
		setup:    true,
	})
	a.wantSource(t, "in setup", blessKey, "Brisa", 2)
	a.removeFromSetup(t, e, "Brisa")
	a.wantSource(t, "after the cleric is removed", blessKey, "", 2)
	e = a.mustJoinLate(t, e, a.bri)
	a.wantSource(t, "after the cleric comes in again", blessKey, "Brisa", 2)
	if got := byLabel(t, a.get(t, a.master), "Brisa").GetConcentrationSpell(); got != blessKey {
		t.Errorf("Brisa concentrates on %q after coming in again, want %q", got, blessKey)
	}
	a.endBlessing(t, e, false)
	if n := a.combatRows(t, blessKey); n != 0 {
		t.Errorf("%d Bless effects after the concentration ended, want none", n)
	}
}

func TestRemovingAnNPCCasterInSetupAnchorsTheClockOnTheTarget(t *testing.T) {
	t.Parallel()
	a, npc := npcCaster(t, "class:cleric", "subclass:life", blessKey)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: npc.GetId()}},
		npcRolls: []int{1},
		players:  map[string]int32{"Toren": 18},
		setup:    true,
	})
	a.wantSource(t, "in setup", blessKey, "Acolyte", 1)
	toren := a.id(t, "Toren")
	a.removeFromSetup(t, e, "Acolyte")
	a.wantSource(t, "after the cleric is removed", blessKey, "", 1)
	if got := a.clockOf(t, blessKey); !strings.Contains(got, " "+toren+" ") || !strings.HasPrefix(got, toren) {
		t.Errorf("the clock after the removal = %s, want it anchored on Toren", got)
	}
}

// The undo of the entry of a caster whose spell is in the fight leaves every row and every reading as it was.
func TestUndoOfTheEntryOfACasterPutsItsSpellBack(t *testing.T) {
	t.Parallel()
	a := blessedParty(t)
	e := a.lateParty(t)
	w := newUndoWatch(t, a)
	w.run(t, "the caster of an effect in the fight comes in", nil, func() { a.mustJoinLate(t, e, a.bri) })
}

// playerReadings is what the target's player, two other players and the table screen read of the
// combat, without the two texts of an effect that depend on whether it has a source: where it is from and its clock.
func (a *armed) playerReadings(t *testing.T, e *playv1.Encounter) (map[string]proto.Message, []string) {
	t.Helper()
	res, err := a.master.screen.GetTableScreen(t.Context(), connect.NewRequest(&playv1.GetTableScreenRequest{CampaignId: a.campaignID}))
	if err != nil {
		t.Fatalf("GetTableScreen() error = %v", err)
	}
	out := map[string]proto.Message{"the table screen": res.Msg.GetStage()}
	var origins []string
	for name, u := range map[string]*user{"the target's player": a.caio, "another player": a.ana, "a third player": a.bia} {
		view := a.get(t, u)
		view.Revision = 0
		for _, c := range view.GetCombatants() {
			for _, f := range c.GetEffects() {
				origins = append(origins, f.GetOriginPt())
				f.OriginPt, f.ClockTextPt = "", ""
			}
		}
		out[name] = view
		log := a.log(t, u, e)
		out[name+"'s log"] = &playv1.ListCombatLogResponse{Rounds: log.GetRounds(), LastSeq: log.GetLastSeq()}
	}
	return out, origins
}

func TestAHiddenCasterComingInTellsThePlayersNothing(t *testing.T) {
	t.Parallel()
	a, npc := npcCaster(t, "class:cleric", "subclass:life", blessKey)
	e := a.lateParty(t)
	a.showCombat(t)
	before, _ := a.playerReadings(t, e)
	a.mustJoinLate(t, e, npc)
	a.wantSource(t, "after the hidden caster comes in", blessKey, "Acolyte", 1)
	after, origins := a.playerReadings(t, e)
	for name, was := range before {
		if !proto.Equal(was, after[name]) {
			t.Errorf("%s reads a difference:\n%v\n%v", name, was, after[name])
		}
		if text := protojson.Format(after[name]); strings.Contains(text, "Acolyte") {
			t.Errorf("%s reads the name of the hidden caster: %s", name, text)
		}
	}
	for _, origin := range origins {
		if origin != unseenOrigin {
			t.Errorf("a player reads the origin %q, want %q", origin, unseenOrigin)
		}
	}
	if len(origins) == 0 {
		t.Error("no player reads an effect, want the one on Toren")
	}
}
