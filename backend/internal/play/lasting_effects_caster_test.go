package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// The caster of an effect that is in the fight before it comes in (SRD 5.1, "Duration", Concentration). These tests need
// the database, but for the last one.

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
	a.wantSourceID(t, when, key, want, n)
}

// wantSourceID is wantSource by the combatant's ID.
func (a *armed) wantSourceID(t *testing.T, when, key, want string, n int) {
	t.Helper()
	var total, ok int
	if err := a.h.pool.QueryRow(t.Context(),
		`SELECT count(*), count(*) FILTER (WHERE COALESCE(source_id::TEXT, '') = $2) FROM combatant_states WHERE source_key = $1`,
		key, want).Scan(&total, &ok); err != nil {
		t.Fatalf("read the sources: %v", err)
	}
	if total != n || ok != n {
		t.Errorf("%s: %d effects of %s, %d sourced by %q; want %d and %d", when, total, key, ok, want, n, n)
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
	a.hurt(t, a.bri, 0)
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

// removeFromSetup is RemoveCombatant, as the master, in setup or in a running fight.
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

// playerReadings is all that the target's player, two other players and the table screen read of the combat. A player's
// revision counts every change of a fight with no fog, the master's private ones too, so it is left out.
func (a *armed) playerReadings(t *testing.T, e *playv1.Encounter) map[string]proto.Message {
	t.Helper()
	res, err := a.master.screen.GetTableScreen(t.Context(), connect.NewRequest(&playv1.GetTableScreenRequest{CampaignId: a.campaignID}))
	if err != nil {
		t.Fatalf("GetTableScreen() error = %v", err)
	}
	out := map[string]proto.Message{"the table screen": res.Msg.GetStage()}
	for name, u := range map[string]*user{"the target's player": a.caio, "another player": a.ana, "a third player": a.bia} {
		view := a.get(t, u)
		view.Revision = 0
		out[name] = view
		out[name+"'s log"] = a.log(t, u, e)
	}
	return out
}

// originsOn are the origins the user reads on the effects of the combatant.
func (a *armed) originsOn(t *testing.T, u *user, label string) []string {
	t.Helper()
	var out []string
	for _, f := range byLabel(t, a.get(t, u), label).GetEffects() {
		out = append(out, f.GetOriginPt())
	}
	return out
}

// hiddenEntry brings the NPC, hidden, into a running fight, and returns what each stream hears of it.
func (a *armed) hiddenEntry(t *testing.T, e *playv1.Encounter, npc *charactersv1.Character) string {
	t.Helper()
	streams := a.listen(t)
	a.mustJoinLate(t, e, npc)
	return a.heard(t, streams)
}

// playersPart is what heard says the players hear, without the master's part.
func playersPart(heard string) string {
	_, players, _ := strings.Cut(heard, "] ")
	return players
}

func TestAHiddenCasterComingInTellsThePlayersNothing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		class, subclass string
		spells          []string
	}{
		"a spell held by concentration": {"class:cleric", "subclass:life", []string{blessKey}},
		"a spell without concentration": {"class:druid", "", []string{longstriderKey}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkHiddenCasterEntry(t, c.class, c.subclass, c.spells[0])
		})
	}
}

// checkHiddenCasterEntry fails unless the players read and hear the same before and after a hidden NPC that cast the
// spell on Toren comes in.
func checkHiddenCasterEntry(t *testing.T, class, subclass, spell string) {
	t.Helper()
	a, npc := npcCaster(t, class, subclass, spell)
	e := a.lateParty(t)
	a.master.markCurrentMap(t, a.campaignID, a.mapID) // the marker of hiddenEntry then changes nothing that is read
	a.showCombat(t)
	before := a.playerReadings(t, e)
	a.wantOrigins(t, a.caio, "before the entry", unseenOrigin)
	a.wantOrigins(t, a.master, "before the entry", "Do mestre")
	heard := a.hiddenEntry(t, e, npc)
	a.wantSource(t, "after the hidden caster comes in", spell, "Acolyte", 1)
	wantSameReadings(t, before, a.playerReadings(t, e), "Acolyte")
	// The same NPC that cast nothing: the players hear no more of this one.
	other, idle := npcCaster(t, class, subclass)
	if want := other.hiddenEntry(t, other.lateParty(t), idle); playersPart(heard) != playersPart(want) {
		t.Errorf("the players hear %s, want %s", playersPart(heard), playersPart(want))
	}
}

// wantSameReadings fails unless every reader reads after what it read before, with no name of the hidden caster.
func wantSameReadings(t *testing.T, before, after map[string]proto.Message, name string) {
	t.Helper()
	for reader, was := range before {
		if !proto.Equal(was, after[reader]) {
			t.Errorf("%s reads a difference:\n%v\n%v", reader, was, after[reader])
		}
		if text := protojson.Format(after[reader]); strings.Contains(text, name) {
			t.Errorf("%s reads the name of the hidden caster: %s", reader, text)
		}
	}
}

// wantOrigins fails unless the user reads one effect on Toren, with the origin.
func (a *armed) wantOrigins(t *testing.T, u *user, when, origin string) {
	t.Helper()
	if got := a.originsOn(t, u, "Toren"); !slices.Equal(got, []string{origin}) {
		t.Errorf("%s: the origins read on Toren are %q, want %q", when, got, origin)
	}
}

// An effect the master adds by hand with no caster is no cast: every reader reads it as the master's.
func TestAnEffectTheMasterAddsByHandReadsAsTheMasters(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	e := a.lateParty(t)
	a.mustAddEffect(t, e, blessKey, []string{"Toren"}, nil)
	a.wantOrigins(t, a.caio, "added by hand", "Do mestre")
}

// spellHolder is the ID of the combatant that concentrates on the spell.
func (a *armed) spellHolder(t *testing.T, spell string) (id string) {
	t.Helper()
	if err := a.h.pool.QueryRow(t.Context(), `SELECT id::TEXT FROM combatants WHERE concentration_spell = $1`, spell).Scan(&id); err != nil {
		t.Fatalf("find who concentrates on %s: %v", spell, err)
	}
	return id
}

// The holder of the spell is the source of the effect of a character that comes in, whatever its place in the order.
func TestALateTargetTakesTheHolderAsItsSource(t *testing.T) {
	t.Parallel()
	a, npc := npcCaster(t, "class:cleric", "subclass:life", blessKey)
	e := a.lateFight(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: npc.GetId(), Count: 2}, {CharacterId: a.goblin.GetId()}},
		npcRolls: []int{1, 1, 1},
		players:  map[string]int32{"Pensantus": 3},
	})
	holder := a.spellHolder(t, blessKey)
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE combatants SET order_index = 100 WHERE id = $1`, holder); err != nil {
		t.Fatalf("put the holder last: %v", err)
	}
	a.mustJoinLate(t, e, a.toren)
	a.wantSourceID(t, "after the target comes in", blessKey, holder, 1)
}

// The other copy's own concentration does not end a spell it does not hold.
func TestACopyThatDoesNotHoldTheSpellIsNeverItsSource(t *testing.T) {
	t.Parallel()
	a, npc := npcCaster(t, "class:cleric", "subclass:life", blessKey)
	e := a.lateFight(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{1},
		players:  map[string]int32{"Toren": 18},
	})
	e = a.mustJoinLate(t, e, npc)
	e = a.mustJoinLate(t, e, npc)
	other := ""
	for _, c := range e.GetCombatants() {
		if strings.HasPrefix(c.GetLabel(), "Acolyte") && c.GetLabel() != "Acolyte" {
			other = c.GetLabel()
		}
	}
	a.concentrate(t, other, webSpell)
	a.removeFromSetup(t, e, "Acolyte")
	e = a.mustJoinLate(t, e, a.pens)
	a.wantSource(t, "with the holder gone", blessKey, "", 1)
	a.endConcentration(t, e, other)
	if n := a.combatRows(t, blessKey); n != 1 {
		t.Errorf("%d Bless effects after the other copy's concentration ended, want 1", n)
	}
}

// A cast keeps its combat while its caster is out of it: put back in a running fight, the caster holds nothing, and the
// end of the combat ends the cast nobody holds.
func TestAnNPCCasterRemovedFromARunningFightIsNotGivenItsSpellAgain(t *testing.T) {
	t.Parallel()
	a, npc := npcCaster(t, "class:cleric", "subclass:life", blessKey)
	e := a.lateParty(t)
	e = a.mustJoinLate(t, e, npc)
	a.removeFromSetup(t, e, "Acolyte")
	a.wantSource(t, "after the cleric is removed", blessKey, "", 1)
	if n := len(a.rowsOf(t, `SELECT id::text FROM spell_casts WHERE spell_key = $1 AND carried_encounter_id = $2`, blessKey, e.GetId())); n != 1 {
		t.Fatalf("%d casts of Bless carried by the combat without their caster, want 1", n)
	}
	e = a.mustJoinLate(t, e, npc)
	if got := byLabel(t, a.get(t, a.master), "Acolyte").GetConcentrationSpell(); got != "" {
		t.Errorf("the Acolyte concentrates on %q after coming in again, want nothing", got)
	}
	a.wantSource(t, "after the cleric comes in again", blessKey, "", 1)
	a.endCombat(t, e)
	if n := len(a.rowsOf(t, `SELECT id::text FROM spell_casts WHERE spell_key = $1 AND status = $2`, blessKey, castActive)); n != 0 {
		t.Errorf("%d casts of Bless are active after the combat, want none", n)
	}
}

// In setup, a second copy of an NPC takes nothing of the cast the first one holds.
func TestACopyOfAnNPCAddedInSetupTakesNoConcentration(t *testing.T) {
	t.Parallel()
	a, npc := npcCaster(t, "class:cleric", "subclass:life", blessKey)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: npc.GetId()}},
		npcRolls: []int{1},
		players:  map[string]int32{"Toren": 18},
		setup:    true,
	})
	holder := a.spellHolder(t, blessKey)
	a.mustJoinLate(t, e, npc)
	if n := len(a.rowsOf(t, `SELECT id::text FROM combatants WHERE concentration_spell = $1`, blessKey)); n != 1 {
		t.Errorf("%d combatants concentrate on Bless, want 1", n)
	}
	a.wantSourceID(t, "after the second copy", blessKey, holder, 1)
}

// The cast a late caster carries has, when the combat ends, the time its effects in the fight have left.
func TestLateJoinACarriedSpellKeepsTheTimeOfItsEffects(t *testing.T) {
	t.Parallel()
	a, npc := blessedNPC(t)
	e := a.lateParty(t)
	a.setRound(t, e, 5)
	a.mustJoinLate(t, e, npc)
	a.setRound(t, e, 8)
	a.endCombat(t, e)
	a.wantBlessSeconds(t, 18, "three rounds left of the effect on Toren")
}

// The source of a cast held by concentration is the combatant that concentrates on its spell, or none.
func TestTheSourceOfAConcentrationCastIsItsHolderAlone(t *testing.T) {
	t.Parallel()
	bless, web := blessKey, webSpell
	copyOf := func(id string, spell *string) playdb.Combatant {
		return playdb.Combatant{ID: id, CharacterID: "npc", Kind: kindNPC, ConcentrationSpell: spell}
	}
	for name, c := range map[string]struct {
		cs            []playdb.Combatant
		concentrating bool
		want          string
	}{
		"the holder is not the first":    {[]playdb.Combatant{copyOf("a", nil), copyOf("b", &bless)}, true, "b"},
		"nobody holds it":                {[]playdb.Combatant{copyOf("a", nil), copyOf("b", &web)}, true, ""},
		"a cast without concentration":   {[]playdb.Combatant{copyOf("a", &web), copyOf("b", nil)}, false, "a"},
		"the caster is not in the fight": {nil, false, ""},
	} {
		got, ok := casterCombatantOf(c.cs, "npc", blessKey, c.concentrating)
		if got.ID != c.want || ok != (c.want != "") {
			t.Errorf("%s: casterCombatantOf() = %q, %v; want %q", name, got.ID, ok, c.want)
		}
	}
}
