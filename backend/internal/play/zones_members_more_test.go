package play

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/undotest"
)

// The undo, the log line and the privacy of the master's edit of who is in an area. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

// moonbeamOfToren is the fight without a map where Toren, a player's druid, cast Moonbeam listing the labels.
func moonbeamOfToren(t *testing.T, labels ...string) *cave {
	t.Helper()
	c := druidCave(t)
	c.theatreZoneFight(t)
	c.toughen(t, "Goblin")
	c.castListed(t, c.caio, "Toren", moonbeamKey, 2, labels...)
	return c
}

func TestTheUndoOfAnEditPutsTheAreaBack(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		spell string
		build func(*testing.T) *cave
		to    []string
	}{
		"an NPC caught":            {moonbeamKey, emptyBeam, []string{"Ogro"}},
		"a player asked":           {moonbeamKey, emptyBeam, []string{"Pensantus"}},
		"the restrained taken out": {entangleKey, entangledOgre, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := tt.build(t)
			w := newUndoWatch(t, c.armed)
			w.run(t, name, nil, func() { c.mustSetMembers(t, tt.spell, c.members(t, tt.to...)) })
			if c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) != nil {
				t.Error("Pensantus's player is still asked the save of the edit that was undone")
			}
		})
	}
}

// emptyBeam is moonbeamOfToren listing nobody.
func emptyBeam(t *testing.T) *cave {
	t.Helper()
	return moonbeamOfToren(t)
}

// entangledOgre is the fight of the NPC druid whose Entangle restrained the ogre at the cast.
func entangledOgre(t *testing.T) *cave {
	t.Helper()
	c := conjurerFight(t, "class:druid", entangleKey, true)
	c.h.roller.queue(1, 1, 1, 1, 1, 1)
	if _, err := c.castAt(t, c.master, conjurer, entangleKey, 1, nil, "Ogro"); err != nil {
		t.Fatalf("CastSpell(Entangle) error = %v", err)
	}
	return c
}

func TestAnEditIsNotUndoneOnceItsSaveWasAnswered(t *testing.T) {
	t.Parallel()
	c := moonbeamOfToren(t)
	c.mustSetMembers(t, moonbeamKey, c.members(t, "Pensantus"))
	e := c.get(t, c.master)
	edit := c.log(t, c.master, e).GetUndoableEventId()
	w := c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil {
		t.Fatal("Pensantus's player is asked no save")
	}
	c.h.roller.queue(5, 5)
	if _, err := c.rollEffectSave(t, c.ana, e, w.GetId(), effectSaveFace(20)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	if err := c.undo(t, c.master, e, edit); err == nil {
		t.Error("the edit was undone after the save it asked was answered")
	}
	c.wantMembers(t, c.oneZone(t, c.master, moonbeamKey), "Pensantus")
}

// membersLines are the lines of an edit that u reads of the zone of the spell.
func (c *cave) membersLines(t *testing.T, u *user, spell string) []*playv1.CombatLogZoneMembers {
	t.Helper()
	var out []*playv1.CombatLogZoneMembers
	for _, en := range c.zoneLines(t, u, spell) {
		if en.GetEffect().GetChange() == playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_ZONE_MEMBERS_SET {
			out = append(out, en.GetZoneMembers())
		}
	}
	return out
}

// The line of an edit is the master's alone, for a creature the players see and for a hidden one.
func TestTheLineOfAnEditIsTheMastersAlone(t *testing.T) {
	t.Parallel()
	for name, hidden := range map[string]bool{"a seen creature": false, "a hidden creature": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := moonbeamOfToren(t, "Ogro")
			if hidden {
				c.hide(t, "Goblin")
			}
			c.mustSetMembers(t, moonbeamKey, c.members(t, "Goblin"))
			lines := c.membersLines(t, c.master, moonbeamKey)
			if len(lines) != 1 {
				t.Fatalf("the master reads %d lines of the edit, want 1", len(lines))
			}
			want := &playv1.CombatLogZoneMembers{AddedIds: []string{c.id(t, "Goblin")}, RemovedIds: []string{c.id(t, "Ogro")}}
			if !proto.Equal(lines[0], want) {
				t.Errorf("zone_members = %v, want %v", lines[0], want)
			}
			c.playersReadNoEdit(t)
		})
	}
}

func (c *cave) playersReadNoEdit(t *testing.T) {
	t.Helper()
	for who, u := range map[string]*user{"caio": c.caio, "ana": c.ana} {
		if got := c.membersLines(t, u, moonbeamKey); len(got) != 0 {
			t.Errorf("%s reads the lines of the edit %v", who, got)
		}
	}
}

// A defeated member is not in the list the master reads, so an edit neither takes it out nor says that it left.
func TestAnEditKeepsADefeatedMember(t *testing.T) {
	t.Parallel()
	c := moonbeamOfToren(t, "Goblin")
	goblin := c.id(t, "Goblin")
	c.execSQL(t, `UPDATE combatants SET defeated = true, hp_current = 0 WHERE id = $1`, goblin)
	c.wantMembers(t, c.oneZone(t, c.master, moonbeamKey))
	c.mustSetMembers(t, moonbeamKey, c.members(t, "Ogro"))
	lines := c.membersLines(t, c.master, moonbeamKey)
	want := &playv1.CombatLogZoneMembers{AddedIds: []string{c.id(t, "Ogro")}}
	if len(lines) != 1 || !proto.Equal(lines[0], want) {
		t.Errorf("the lines of the edit = %v, want %v", lines, want)
	}
	c.execSQL(t, `UPDATE combatants SET defeated = false, hp_current = 7 WHERE id = $1`, goblin)
	c.wantMembers(t, c.oneZone(t, c.master, moonbeamKey), "Ogro", "Goblin")
}

// editReads is what two players (the caster's and another) and the table screen read after the master edited Toren's
// Moonbeam, and what their streams and the master's heard. The goblin is hidden after the cast; listed are the creatures
// of the cast, and to the list the edit sends (nil for no edit).
func editReads(t *testing.T, listed, to []string) (reads []string, players, master int) {
	t.Helper()
	c := moonbeamOfToren(t, listed...)
	c.hide(t, "Goblin")
	w := newUndoWatch(t, c.armed)
	caio, ana, gm := c.caio.watch(t, c.campaignID), c.ana.watch(t, c.campaignID), c.master.watch(t, c.campaignID)
	for _, s := range []*watcher{caio, ana, gm} {
		s.ready(t)
	}
	if to != nil {
		c.mustSetMembers(t, moonbeamKey, c.members(t, to...))
	}
	c.master.markCurrentMap(t, c.campaignID, c.mapID, caio, ana, gm)
	players = len(caio.beforeMarker(t)) + len(ana.beforeMarker(t))
	master = len(gm.beforeMarker(t))
	return c.whatPlayersRead(t, w, moonbeamKey), players, master
}

// An edit that adds or takes out a hidden creature changes nothing a player or the table screen reads or hears.
func TestAnEditOfAHiddenMemberTellsThePlayersNothing(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ listed, to []string }{
		"it is added":     {[]string{"Ogro"}, []string{"Ogro", "Goblin"}},
		"it is taken out": {[]string{"Ogro", "Goblin"}, []string{"Ogro"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			with, players, master := editReads(t, tt.listed, tt.to)
			without, _, _ := editReads(t, tt.listed, nil)
			if d := undotest.Difference(unnumbered(without), unnumbered(with)); len(d) != 0 {
				t.Errorf("with the edit a player or the screen reads another thing:\n%v", d)
			}
			if players != 0 {
				t.Errorf("the players heard %d events of the edit, want none", players)
			}
			if master == 0 {
				t.Error("the master heard nothing of the edit")
			}
		})
	}
}

func TestAnEditThatAddsASeenCreatureReachesThePlayers(t *testing.T) {
	t.Parallel()
	c := moonbeamOfToren(t, "Ogro")
	ana := c.ana.watch(t, c.campaignID)
	ana.ready(t)
	c.mustSetMembers(t, moonbeamKey, c.members(t, "Ogro", "Goblin"))
	c.master.markCurrentMap(t, c.campaignID, c.mapID, ana)
	if len(ana.beforeMarker(t)) == 0 {
		t.Error("another player heard nothing of a seen creature that came in")
	}
	c.wantMembers(t, c.oneZone(t, c.ana, moonbeamKey), "Ogro", "Goblin")
}

// A hidden creature with Legendary Resistance is asked without holding anybody.
func TestAnEditThatAddsAHiddenCreatureAsksAQuietSave(t *testing.T) {
	t.Parallel()
	c := druidCave(t)
	e := c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: c.ogre.GetId()}, {CharacterId: c.goblins.GetId()}},
		npcRolls: []int{2, 2},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 5},
		reveal:   []string{"Ogro", "Goblin"},
		theatre:  true,
		setup:    true,
	})
	c.h.roller.queue(3)
	c.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = lichKey, 1, "Lich", new(false)
	})
	c.begin(t, c.get(t, c.master))
	c.castListed(t, c.caio, "Toren", moonbeamKey, 2)
	c.declineCounterspell(t)
	c.setHidden(t, c.get(t, c.master), "Lich")
	res := c.mustSetMembers(t, moonbeamKey, c.members(t, "Lich"))
	c.wantAdded(t, res, map[string]playv1.SpellZoneMemberOutcome{"Lich": saveAsked})
	w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil || !w.GetHoldsNothing() {
		t.Fatalf("the master's window = %v, want the hidden lich's save, holding nothing", w)
	}
	c.noWait(t)
	if ids := c.oneZone(t, c.caio, moonbeamKey).GetOccupantIds(); slices.Contains(ids, c.id(t, "Lich")) {
		t.Errorf("the caster's player reads the hidden lich inside: %v", ids)
	}
}

// The save of a hidden creature is quiet when the caster is an NPC too.
func TestAnEditThatAddsAHiddenCreatureIsQuietForAnNPCsArea(t *testing.T) {
	t.Parallel()
	c := conjurerFight(t, "class:druid", moonbeamKey, true)
	c.castListed(t, c.master, conjurer, moonbeamKey, 2)
	c.h.roller.queue(3)
	c.mustAddMonsters(t, c.get(t, c.master), func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = lichKey, 1, "Lich", new(true)
	})
	c.wantAdded(t, c.mustSetMembers(t, moonbeamKey, c.members(t, "Lich")), map[string]playv1.SpellZoneMemberOutcome{"Lich": saveAsked})
	w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil || !w.GetHoldsNothing() {
		t.Fatalf("the master's window = %v, want the hidden lich's save, holding nothing", w)
	}
	c.noWait(t)
}

// A catch that takes the caster down ends the area, and nobody listed after it is asked.
func TestAnEditThatEndsTheAreaAsksNobodyElse(t *testing.T) {
	t.Parallel()
	c := conjurerFight(t, "class:druid", moonbeamKey, true)
	c.castListed(t, c.master, conjurer, moonbeamKey, 2)
	c.execSQL(t, `UPDATE combatants SET hp_current = 1 WHERE id = $1`, c.id(t, conjurer))
	c.h.roller.queue(1, 5, 5)
	c.mustSetMembers(t, moonbeamKey, c.members(t, conjurer, "Pensantus"))
	if zs := zonesOf(c.get(t, c.master), moonbeamKey); len(zs) != 0 {
		t.Fatalf("zones = %v, want none: the caster is down", zs)
	}
	if w := c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); w != nil {
		t.Errorf("Pensantus's player is asked %v by an area that ended", w)
	}
}

// The undo of an edit no player was told of tells the master alone.
func TestTheUndoOfAHiddenMembersEditTellsThePlayersNothing(t *testing.T) {
	t.Parallel()
	c := moonbeamOfToren(t, "Ogro")
	c.hide(t, "Goblin")
	c.mustSetMembers(t, moonbeamKey, c.members(t, "Ogro", "Goblin"))
	e := c.get(t, c.master)
	edit := c.log(t, c.master, e).GetUndoableEventId()
	caio, ana, gm := c.caio.watch(t, c.campaignID), c.ana.watch(t, c.campaignID), c.master.watch(t, c.campaignID)
	for _, s := range []*watcher{caio, ana, gm} {
		s.ready(t)
	}
	if err := c.undo(t, c.master, e, edit); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	c.master.markCurrentMap(t, c.campaignID, c.mapID, caio, ana, gm)
	if a, b := caio.beforeMarker(t), ana.beforeMarker(t); len(a)+len(b) != 0 {
		t.Errorf("the players' streams heard %v and %v, want nothing", a, b)
	}
	if len(gm.beforeMarker(t)) == 0 {
		t.Error("the master's stream heard nothing of the undo")
	}
}

// The hint of a hidden caster's area: the undo of an edit of it tells the players only of a creature that they read otherwise.
func TestTheUndoOfAnEditOfAHiddenCastersAreaTellsWhoReadsADifference(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		list []string
		told bool
	}{
		"a creature that left the area":           {},
		"a creature that entered it and was hurt": {list: []string{"Ogro", "Goblin"}, told: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := conjurerFight(t, "class:druid", moonbeamKey, true)
			c.toughen(t, "Goblin")
			c.castListed(t, c.master, conjurer, moonbeamKey, 2, "Ogro")
			c.hide(t, conjurer)
			c.mustSetMembers(t, moonbeamKey, c.members(t, tc.list...))
			e := c.get(t, c.master)
			edit := c.log(t, c.master, e).GetUndoableEventId()
			ana, gm := c.ana.watch(t, c.campaignID), c.master.watch(t, c.campaignID)
			for _, s := range []*watcher{ana, gm} {
				s.ready(t)
			}
			if err := c.undo(t, c.master, e, edit); err != nil {
				t.Fatalf("UndoLastAction() error = %v", err)
			}
			c.master.markCurrentMap(t, c.campaignID, c.mapID, ana, gm)
			if got := ana.beforeMarker(t); len(got) > 1 || (len(got) == 1) != tc.told {
				t.Errorf("a player's stream heard %v, want a hint = %v", got, tc.told)
			}
			if len(gm.beforeMarker(t)) == 0 {
				t.Error("the master's stream heard nothing of the undo")
			}
		})
	}
}
