package leaktest

import (
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The name of what a combatant concentrates on (RN-10, RN-22): who does not read it gets the same whole
// answers whatever the spell is. The rows compare GetEncounter, the turn options of the reader's own
// combatant and the table screen's answer; the combat log is not compared here.

const (
	teiaKey, teiaPt         = "spell:web", "Teia"
	paralyzeKey, paralyzePt = "spell:hold-person", "Imobilizar Pessoa"
	concentrationReaders    = 4 // the master, the two players and the table screen
)

// nameTable is a combat on the bandit's turn: the bandit seen by both players and next to Toren.
type nameTable struct {
	w      *world
	bandit string
	// own is the combatant each person asks the turn options of.
	own map[*person]string
}

func newNameTable(t *testing.T) *nameTable {
	t.Helper()
	w := newWorld(t)
	ctx := t.Context()
	bandit, toren, pens := w.combatant(w.bandit), w.combatant(w.toren), w.combatant(w.pens)
	must(w.master.play.AdjustCharacterVitals(ctx, rq(&playv1.AdjustCharacterVitalsRequest{
		CampaignId: w.campaign, CharacterId: w.pens.GetId(), IdempotencyKey: newKey(), ExpectedRevision: w.master.revisionOf(w, w.pens.GetId()), HitPointsCurrent: proto.Int32(4),
	})))
	must(w.master.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: bandit.GetId(), IdempotencyKey: newKey(), Hidden: false})))
	w.placeForced(w.master, w.encounter.GetId(), placement{toren.GetId(), 12, 14}, placement{bandit.GetId(), 13, 14}, placement{pens.GetId(), 12, 13})
	return &nameTable{w: w, bandit: bandit.GetId(), own: map[*person]string{w.master: bandit.GetId(), w.ana: pens.GetId(), w.caio: toren.GetId()}}
}

// concentrate writes what the bandit concentrates on, so the two reads differ in the spell alone.
func (n *nameTable) concentrate(t *testing.T, spell string) {
	t.Helper()
	if _, err := n.w.pool.Exec(t.Context(), `UPDATE combatants SET concentration_spell = $2 WHERE id = $1`, n.bandit, spell); err != nil {
		t.Fatalf("set the bandit's concentration: %v", err)
	}
}

// reads are the whole answers of each reader, the table screen's under a nil person.
func (n *nameTable) reads(t *testing.T) map[*person][]proto.Message {
	t.Helper()
	ctx, w := t.Context(), n.w
	out := map[*person][]proto.Message{}
	for p, id := range n.own {
		out[p] = []proto.Message{
			must(p.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))),
			must(p.combat.GetTurnOptions(ctx, rq(&playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: id}))),
		}
	}
	out[nil] = []proto.Message{must(w.master.screen.GetTableScreen(ctx, rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign})))}
	if len(out) != concentrationReaders {
		t.Fatalf("readers = %d, want %d", len(out), concentrationReaders)
	}
	return out
}

// banditOf is the bandit as a reader's GetEncounter has it.
func (n *nameTable) banditOf(t *testing.T, got []proto.Message) *playv1.Combatant {
	t.Helper()
	for _, c := range got[0].(*playv1.GetEncounterResponse).GetEncounter().GetCombatants() {
		if c.GetId() == n.bandit {
			return c
		}
	}
	t.Fatal("a reader does not see the bandit: the row would compare nothing")
	return nil
}

// compare reads the table with each of the two spells. The players in named read each spell's name; every
// other reader but the master reads the same answers for both, and no name.
func (n *nameTable) compare(t *testing.T, step string, named ...*person) {
	t.Helper()
	n.concentrate(t, teiaKey)
	web := n.reads(t)
	n.concentrate(t, paralyzeKey)
	hold := n.reads(t)
	w := n.w
	seen := map[*person]bool{w.master: true}
	for _, p := range named {
		seen[p] = true
	}
	for p, who := range map[*person]string{w.master: "the master", w.ana: "Ana", w.caio: "Caio"} {
		n.checkName(t, step+": "+who, web[p], seen[p], teiaPt)
		n.checkName(t, step+": "+who, hold[p], seen[p], paralyzePt)
		if p != w.master && n.banditOf(t, web[p]).ConcentrationNameSeen != nil {
			t.Errorf("%s: %s reads the master's choice", step, who)
		}
		if !seen[p] {
			sameAnswers(t, step, who, web[p], hold[p])
		}
	}
	sameAnswers(t, step, "the table screen", web[nil], hold[nil])
}

// checkName checks what one reader reads of the bandit's concentration: that it concentrates, and the
// spell's name only when they read it.
func (n *nameTable) checkName(t *testing.T, step string, got []proto.Message, named bool, spell string) {
	t.Helper()
	want := ""
	if named {
		want = spell
	}
	c := n.banditOf(t, got)
	if !c.GetConcentrating() || c.GetConcentrationSpellNamePt() != want {
		t.Errorf("%s reads concentrating %v and the name %q, want true and %q", step, c.GetConcentrating(), c.GetConcentrationSpellNamePt(), want)
	}
}

func sameAnswers(t *testing.T, step, who string, a, b []proto.Message) {
	t.Helper()
	for i := range a {
		if !proto.Equal(a[i], b[i]) {
			t.Errorf("%s: %s reads the two spells differently:\n%v\n%v", step, who, a[i], b[i])
		}
	}
}

func (n *nameTable) choose(seen bool) {
	must(n.w.master.combat.SetConcentrationNameSeen(n.w.t.Context(), rq(&playv1.SetConcentrationNameSeenRequest{
		CampaignId: n.w.campaign, EncounterId: n.w.encounter.GetId(), CombatantId: n.bandit, IdempotencyKey: newKey(), Seen: seen,
	})))
}

func (n *nameTable) makeAlly() {
	must(n.w.master.combat.SetCombatantSide(n.w.t.Context(), rq(&playv1.SetCombatantSideRequest{
		CampaignId: n.w.campaign, EncounterId: n.w.encounter.GetId(), CombatantId: n.bandit, IdempotencyKey: newKey(), Side: playv1.CombatantSide_COMBATANT_SIDE_PARTY,
	})))
}

func TestRN10_TheNameOfAnEnemysConcentrationIsTheMastersUntilSetSeen(t *testing.T) {
	n := newNameTable(t)
	n.compare(t, "an enemy")
	n.choose(true)
	n.compare(t, "an enemy set to seen", n.w.ana, n.w.caio)
}

func TestRN10_TheNameOfAnAllysConcentrationFollowsTheMastersChoice(t *testing.T) {
	n := newNameTable(t)
	n.makeAlly()
	n.compare(t, "an ally", n.w.ana, n.w.caio)
	n.choose(false)
	n.compare(t, "an ally set to not seen")
}

// An effect the master added by hand, with the enemy as its caster and hidden from the players.
func TestRN10_AHiddenEffectsConcentrationOfAnEnemyIsNotNamed(t *testing.T) {
	n := newNameTable(t)
	w := n.w
	must(w.master.lasting.AddLastingEffect(t.Context(), rq(&playv1.AddLastingEffectRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey(), CatalogKey: "spell:bless",
		CasterId: n.bandit, TargetIds: []string{n.bandit}, PlayerVisible: proto.Bool(false), Concentration: proto.Bool(true),
	})))
	got := n.reads(t)
	if c := n.banditOf(t, got[w.master]); c.GetConcentrationSpell() != "spell:bless" {
		t.Fatalf("the master reads the concentration %q, want spell:bless", c.GetConcentrationSpell())
	}
	for p, who := range map[*person]string{w.ana: "Ana", w.caio: "Caio", nil: "the table screen"} {
		for _, m := range got[p] {
			body, err := protojson.Marshal(m)
			if err != nil {
				t.Fatalf("marshal the answer: %v", err)
			}
			if contains(body, "spell:bless") || contains(body, "Bênção") {
				t.Errorf("%s reads the spell of the hidden effect: %s", who, body)
			}
		}
	}
	n.compare(t, "an enemy with a hidden effect")
}

// The choice for a combatant that concentrates on nothing changes nothing a player reads: only the
// master's stream hears.
func TestRN10_ChoosingWithNoConcentrationSendsPlayersNoHint(t *testing.T) {
	n := newNameTable(t)
	got := n.w.hiddenOnlyEvents(func() {
		n.choose(true)
		n.choose(false)
	})
	requireOnlyMaster(t, n.w, got, "the name of no concentration being chosen")
}
