package play

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	maplink "github.com/PuraFome/meuRPG/backend/internal/maps/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/live"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The players who read a difference are told the combat changed: after an undo, a change made by hand to a creature that held
// somebody, a move out of reach and the end of an area. These need the database.

// wantHints runs the step and counts the combat changed hints: master of them for the master, one for each player of players,
// none for the others. The table screen, which hears what the master hears, gets a `changed`.
func (a *armed) wantHints(t *testing.T, master int, players string, step func()) {
	t.Helper()
	clock := newScreenClock()
	a.h.svc.live.ScreenAfter = clock.after
	tv := a.watchScreen(t, a.master)
	tv.ready(t)
	streams := a.listen(t)
	step()
	clock.fire(t)
	tv.changed(t)
	heard := a.heard(t, streams)
	for _, name := range append(strings.Fields(everyPlayer), "master") {
		want := 0
		switch {
		case name == "master":
			want = master
		case strings.Contains(players, name):
			want = 1
		}
		_, after, _ := strings.Cut(heard, name+"[")
		got, _, _ := strings.Cut(after, "]")
		if n := strings.Count(got, "EncounterChanged"); n != want {
			t.Errorf("%s got %d hints, want %d (heard %s)", name, n, want, heard)
		}
	}
}

// holdsFast has grappler hold grappled with a grapple.
func (a *armed) holdsFast(t *testing.T, grappler, grappled string) {
	t.Helper()
	a.setConditions(t, a.get(t, a.master), grappled, "condition:grappled")
	a.execSQL(t, `INSERT INTO combat_holds (grappled_id, encounter_id, grappler_id, escape_dc, created_at) SELECT $1, encounter_id, $2, 10, now() FROM combatants WHERE id = $1`,
		a.id(t, grappled), a.id(t, grappler))
}

// unseenCasterCase is who the concentration of a creature no player sees holds an effect on, and who reads it.
type unseenCasterCase struct {
	target, audience string // "" for nobody, and for an effect all read
	hidden           bool   // the target is marked hidden
	sql              string // what else holds of the target
	told             string
}

var unseenCasterCases = map[string]unseenCasterCase{
	"nothing held":                      {},
	"on a hidden creature":              {target: "Goblin 3", hidden: true},
	"on a creature one player sees":     {target: "Capitão Goblin", sql: paralyzedByIt, told: "ana"},
	"on a character, everybody's":       {target: "Toren", sql: paralyzedByIt, told: everyPlayer},
	"on a character, its owner's alone": {target: "Toren", audience: "owner", told: "caio"},
}

// unseenCasterFight is the cave with a hidden goblin that concentrates, with the effect of tc.
func unseenCasterFight(t *testing.T, tc unseenCasterCase) (*fogCave, *playv1.Encounter) {
	t.Helper()
	f := newFogCave(t)
	f.fight(t)
	f.stage(t)
	f.concentrate(t, "Goblin 1", "spell:hold-person")
	f.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, f.id(t, "Goblin 1"))
	if tc.target != "" {
		f.execSQL(t, `INSERT INTO combatant_states (encounter_id, combatant_id, kind, started_round, created_at, group_id, source_key, source_kind, duration_kind, concentration, source_id, player_visible, audience)
			SELECT encounter_id, id, 'effect', 1, now(), gen_random_uuid(), 'spell:hold-person', 'spell', 'concentration', true, $2, true, $3 FROM combatants WHERE id = $1`,
			f.id(t, tc.target), f.id(t, "Goblin 1"), cmp.Or(tc.audience, "all"))
		if tc.sql != "" {
			f.execSQL(t, `UPDATE combatant_states SET condition_keys = '{condition:paralyzed}' WHERE combatant_id = $1`, f.id(t, tc.target))
			f.execSQL(t, tc.sql, f.id(t, tc.target))
		}
		if tc.hidden {
			f.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, f.id(t, tc.target))
		}
	}
	e := f.get(t, f.master)
	return f, e
}

func TestTheUndoOfAChangeTellsWhoReadsTheDifference(t *testing.T) {
	t.Parallel()
	for road, end := range map[string]func(t *testing.T, f *fogCave, e *playv1.Encounter){
		"a condition": func(t *testing.T, f *fogCave, e *playv1.Encounter) {
			t.Helper()
			f.setConditions(t, e, "Goblin 1", "condition:incapacitated")
		},
		"hit points at zero": func(t *testing.T, f *fogCave, e *playv1.Encounter) {
			t.Helper()
			f.adjustForDC(t, e, "Goblin 1", newKey(), damageHP(500))
		},
	} {
		for name, tc := range unseenCasterCases {
			t.Run(road+", "+name, func(t *testing.T) {
				t.Parallel()
				f, e := unseenCasterFight(t, tc)
				end(t, f, e)
				f.wantHints(t, 1, tc.told, func() { f.mustUndo(t, f.get(t, f.master)) })
			})
		}
	}
	t.Run("a creature in sight", func(t *testing.T) {
		t.Parallel()
		a := newCasters(t)
		e := a.closeFight(t)
		a.setConditions(t, e, "Goblin", "condition:prone")
		a.wantHints(t, 1, everyPlayer, func() { a.mustUndo(t, a.get(t, a.master)) })
	})
}

// heldFight is closeFight with Draco beside the goblin, and the goblin holding grappled ("" for nobody), hidden or not.
func heldFight(t *testing.T, grappled string, hiddenGoblin, hiddenHeld bool) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newCasters(t)
	e := a.closeFight(t)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = adultRedDragon, 1, "Draco", new(false)
	})
	a.put(t, "Draco", 5, 2)
	if grappled != "" {
		a.holdsFast(t, "Goblin", grappled)
	}
	if hiddenHeld {
		a.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, a.id(t, grappled))
	}
	if hiddenGoblin {
		a.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, a.id(t, "Goblin"))
	}
	e = a.get(t, a.master)
	return a, e
}

func TestAChangeByHandOfACreatureThatHeldTellsWhoReadsTheDifference(t *testing.T) {
	t.Parallel()
	fall := func(t *testing.T, a *armed, e *playv1.Encounter) {
		t.Helper()
		a.adjustForDC(t, e, "Goblin", newKey(), damageHP(500))
	}
	wound := func(t *testing.T, a *armed, e *playv1.Encounter) {
		t.Helper()
		a.adjustForDC(t, e, "Goblin", newKey(), damageHP(1))
	}
	incapacitate := func(t *testing.T, a *armed, e *playv1.Encounter) {
		t.Helper()
		a.setConditions(t, e, "Goblin", "condition:incapacitated")
	}
	for name, tc := range map[string]struct {
		grappled         string
		seen, hiddenHeld bool // the goblin is in sight; the one held is marked hidden
		change           func(t *testing.T, a *armed, e *playv1.Encounter)
		told             string
	}{
		"falls, holding a character":                 {grappled: "Brisa", change: fall, told: everyPlayer},
		"falls, holding a creature in sight":         {grappled: "Draco", change: fall, told: everyPlayer},
		"falls, holding a hidden creature":           {grappled: "Draco", hiddenHeld: true, change: fall},
		"falls, holding nobody":                      {change: fall},
		"is incapacitated, holding a character":      {grappled: "Brisa", change: incapacitate, told: everyPlayer},
		"is incapacitated, holding nobody":           {change: incapacitate},
		"is wounded and still holds":                 {grappled: "Brisa", change: wound},
		"in sight, is wounded":                       {seen: true, change: wound, told: everyPlayer},
		"in sight, is incapacitated, holding nobody": {seen: true, change: incapacitate, told: everyPlayer},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := heldFight(t, tc.grappled, !tc.seen, tc.hiddenHeld)
			a.wantHints(t, 1, tc.told, func() { tc.change(t, a, e) })
		})
	}
}

func TestTheFallOfAHiddenHolderOnAFogMapTellsWhoSeesTheOneHeld(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ grappled, told string }{
		"a creature one player sees": {grappled: "Capitão Goblin", told: "ana"},
		"a character":                {grappled: "Toren", told: everyPlayer},
		"nobody":                     {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFogCave(t)
			f.fight(t)
			f.stage(t)
			if tc.grappled != "" {
				f.holdsFast(t, "Goblin 1", tc.grappled)
			}
			f.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, f.id(t, "Goblin 1"))
			e := f.get(t, f.master)
			f.wantHints(t, 1, tc.told, func() { f.adjustForDC(t, e, "Goblin 1", newKey(), damageHP(500)) })
		})
	}
}

// A move that takes the one held out of reach is told to who reads it, the master alone when both are hidden. A move that
// ends nothing sends no hint.
func TestAMoveOutOfReachTellsWhoReadsTheDifference(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		grappled, moved  string
		seen, hiddenHeld bool
		col, row         int32
		master           int
		told             string
	}{
		"a character held":                  {grappled: "Brisa", moved: "Brisa", col: 8, row: 8, master: 1, told: everyPlayer},
		"a creature in sight held":          {grappled: "Draco", moved: "Draco", col: 10, row: 7, master: 1, told: everyPlayer},
		"a hidden creature held":            {grappled: "Draco", moved: "Draco", hiddenHeld: true, col: 10, row: 7, master: 1},
		"a creature that held nobody":       {moved: "Brisa", col: 8, row: 8},
		"a creature in sight, holding none": {moved: "Goblin", seen: true, col: 8, row: 8},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, _ := heldFight(t, tc.grappled, !tc.seen, tc.hiddenHeld)
			a.wantHints(t, tc.master, tc.told, func() {
				a.put(t, tc.moved, tc.col, tc.row)
			})
		})
	}
}

// The end by hand of the area of a hidden caster is told to who stood in it.
func TestTheMasterEndingAHiddenCastersAreaTellsWhoStoodInIt(t *testing.T) {
	t.Parallel()
	c, e := silencedFight(t, areaCases["a character"])
	c.wantHints(t, 1, "caio", func() { c.endConcentrationOf(t, e, "Goblin") })
}

// A move that opens a wait is told to who reads the wait.
func TestAMoveThatOpensAWaitTellsWhoReadsIt(t *testing.T) {
	t.Parallel()
	c := zoneCave(t)
	e := c.zoneFight(t)
	c.mustMove(t, c.master, "Pensantus", 17, 7)
	c.passTo(t, e, "Pensantus")
	c.mustCastArea(t, c.ana, "Pensantus", webKey, slotOfLevel(2), at(18, 3), nil)
	c.wantPlayersHeard(t, everyPlayer, func() { c.mustMove(t, c.master, "Brisa", 19, 4) })
	if c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) == nil {
		t.Fatal("the move opened no wait")
	}
}

// On a fog map, the undo of a condition tells the area of a hidden caster to who stands in it when it does something to them;
// the undo of an asked save asks every area.
func TestTheUndoOfAHiddenCastersAreaTellsWhoItActsOn(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		road, spell, told string // the spell "" is Silence
	}{
		"an area that does nothing to who stands in it":                      {road: "a condition", spell: "spell:moonbeam"},
		"an area that does something":                                        {road: "a condition", told: "caio"},
		"the undo of an asked save asks every area, one that does nothing":   {road: "an asked save", spell: "spell:moonbeam", told: "caio"},
		"the undo of an asked save asks every area, one that does something": {road: "an asked save", told: "caio"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, e := silencedFightIn(t, newFogCaveWith(t, silenceCave(t)).cave, areaHolding{who: "Toren", spell: tc.spell})
			concentrationRoads[tc.road].end(t, c.armed, e)()
			c.wantHints(t, 1, tc.told, func() { c.mustUndo(t, c.get(t, c.master)) })
		})
	}
}

// The undo of an edit of who is in a hidden caster's area, without a map, is told to who came or went.
func TestTheUndoOfAListOfAnAreaTellsWhoCameOrWent(t *testing.T) {
	t.Parallel()
	c := silenceCave(t)
	c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: c.ogre.GetId()}, {CharacterId: c.goblins.GetId()}},
		npcRolls: []int{2, 2},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 5},
		reveal:   []string{"Ogro", "Goblin"},
		theatre:  true,
	})
	c.castListed(t, c.caio, "Toren", silenceKey, 2, "Ogro")
	goblin := c.id(t, "Goblin")
	c.execSQL(t, `UPDATE spell_zones SET owner_id = $2 WHERE encounter_id = $1`, c.get(t, c.master).GetId(), goblin)
	c.execSQL(t, `UPDATE combatants SET concentration_spell = NULL WHERE id = $1`, c.id(t, "Toren"))
	c.execSQL(t, `UPDATE combatants SET concentration_spell = $2, hidden = true WHERE id = $1`, goblin, silenceKey)
	c.mustSetMembers(t, silenceKey, c.members(t, "Ogro", "Toren"))
	c.wantHints(t, 1, "caio", func() { c.mustUndo(t, c.get(t, c.master)) })
}

// The undo that brings back a grapple of a hidden creature is told to the holder's player.
func TestTheUndoThatBringsBackAGrappleTellsTheHoldersPlayer(t *testing.T) {
	t.Parallel()
	f := newFogCave(t)
	f.fight(t)
	f.stage(t)
	f.mustMove(t, f.master, "Goblin 1", 7, 7)
	f.mustMove(t, f.master, "Toren", 6, 7)
	f.holdsFast(t, "Toren", "Goblin 1")
	f.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, f.id(t, "Goblin 1"))
	f.setConditions(t, f.get(t, f.master), "Goblin 1")
	holds := func() int {
		t.Helper()
		return f.count(t, `SELECT count(*) FROM combat_holds WHERE grappled_id = $1`, f.id(t, "Goblin 1"))
	}
	if n := holds(); n != 0 {
		t.Fatalf("holds after the grapple is taken off = %d, want 0", n)
	}
	f.wantHints(t, 1, "caio", func() { f.mustUndo(t, f.get(t, f.master)) })
	if n := holds(); n != 1 {
		t.Errorf("holds after the undo = %d, want 1", n)
	}
}

// An answer to a kept save that ends a grapple, and its undo, are told to who reads the one held.
func TestTheUndoOfAKeptSaveThatEndedAGrappleTellsWhoReadsTheOneHeld(t *testing.T) {
	t.Parallel()
	a, _ := quietFightAgainst(t, blueDragon, []string{"Draco"}, "Draco")
	a.put(t, "Goblin", 11, 5)
	a.put(t, "Toren", 7, 8) // beside the dragon, out of the fireball
	a.setRules(t, func(r *campaignsv1.TableRules) {
		r.HiddenAreaHits = campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_KEEP_HIDDEN
	})
	a.holdsFast(t, "Draco", "Toren")
	a.execSQL(t, `UPDATE combatants SET hp_current = 1 WHERE id = $1`, a.id(t, "Draco"))
	w := fireballWithItsRoll(t, a)
	holds := func() int {
		t.Helper()
		return a.count(t, `SELECT count(*) FROM combat_holds WHERE grappler_id = $1`, a.id(t, "Draco"))
	}
	if n := holds(); n != 1 {
		t.Fatalf("holds before the answer = %d, want 1", n)
	}
	a.wantPlayersHeard(t, everyPlayer, func() { a.mustResist(t, w) })
	if n := holds(); n != 0 {
		t.Fatalf("holds after the answer = %d, want 0", n)
	}
	a.wantPlayersHeard(t, everyPlayer, func() { a.undoLast(t, a.get(t, a.master)) })
	if n := holds(); n != 1 {
		t.Errorf("holds after the undo = %d, want 1", n)
	}
}

// The current hit points of an own creature are among what its player reads of it.
func TestTheHitPointsOfAnOwnCreatureAreReadByItsPlayer(t *testing.T) {
	t.Parallel()
	was := playdb.Combatant{ID: "creature", Kind: kindNPC, Hidden: true, UserID: new("caio"), HpCurrent: new(int32(3))}
	is := was
	is.HpCurrent = new(int32(9))
	got := creatureReaders(endState{cs: []playdb.Combatant{was}}, endState{cs: []playdb.Combatant{is}}, nil, "")
	if len(got.own) != 1 || got.own[0].ID != "creature" {
		t.Errorf("creatureReaders() own = %v, want the creature", got.own)
	}
}

// blindFog is a fog whose sight cannot be read.
type blindFog struct{}

func (blindFog) CombatSight(context.Context, pgx.Tx, string, string) (maplink.CombatSight, error) {
	return nil, errors.New("no sight")
}

func (blindFog) CombatMoved(context.Context, string, string, bool, grid.Square, grid.Square) {}

// With no sight to read, everyone is told of a change that has a reader, and the master alone of one that has none.
func TestWithNoSightEveryoneIsToldOnlyOfAChangeWithAReader(t *testing.T) {
	t.Parallel()
	s := &Service{fog: blindFog{}, logger: slog.New(slog.DiscardHandler)}
	enc := playdb.Encounter{ID: "encounter", MapID: new("map")}
	for name, tc := range map[string]struct {
		r    endReaders
		want []live.Audience
	}{
		"no reader": {want: []live.Audience{{Master: true}}},
		"a reader":  {r: endReaders{own: []playdb.Combatant{{UserID: new("caio")}}}, want: []live.Audience{{Master: true}, {Players: true}}},
	} {
		var got []live.Audience
		s.tellReaders(t.Context(), func(_ string, ev live.Event) { got = append(got, ev.Audience) }, "campaign", enc, nil, tc.r)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: told %v, want %v", name, got, tc.want)
		}
	}
}
