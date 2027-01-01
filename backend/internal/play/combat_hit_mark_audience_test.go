package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// Who reads the two rows of a spell that marks one creature: the mark, which is public, is on the marked creature
// alone; the caster's own row is the master's and the caster's player's. The master and a creature's own player read a
// card; the others read the spell's label. These tests need the database (MEURPG_TEST_DATABASE_URL).

// markedLabel is what the spell of these tests has the other players read.
const markedLabel = "Marcado"

// labelledMarkShape is markShape for a spell with a label of its own, which is on the public mark.
func labelledMarkShape(s *rulesv1.TableSpell) {
	markShape(s)
	s.Effect.PlayerLabelPt = markedLabel
}

// markRead is what a reader has of the spell on one combatant: cards of the effect and the spell's label.
type markRead struct{ cards, labels int }

// markReadOn is what u reads of the spell on the combatant.
func (a *armed) markReadOn(t *testing.T, u *user, label string) markRead {
	t.Helper()
	var out markRead
	for _, c := range a.get(t, u).GetCombatants() {
		if c.GetLabel() != label {
			continue
		}
		for _, ef := range c.GetEffects() {
			if ef.GetSourceKey() == tableMark {
				out.cards++
			}
		}
		for _, l := range c.GetEffectLabels() {
			if l.GetTextPt() == markedLabel {
				out.labels++
			}
		}
	}
	return out
}

// wantMarkRows checks what a reader has of the spell on Pensantus and on the Goblin.
func (a *armed) wantMarkRows(t *testing.T, when string, u *user, who string, caster, target markRead) {
	t.Helper()
	if got := a.markReadOn(t, u, "Pensantus"); got != caster {
		t.Errorf("%s: %s reads %+v on the caster, want %+v", when, who, got, caster)
	}
	if got := a.markReadOn(t, u, "Goblin"); got != target {
		t.Errorf("%s: %s reads %+v on the target, want %+v", when, who, got, target)
	}
}

var (
	noMark    = markRead{}
	cardMark  = markRead{cards: 1, labels: 1}
	labelMark = markRead{labels: 1}
)

// markedGoblin is a fight in which Pensantus has marked the Goblin.
func markedGoblin(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newHitCasters(t, labelledMarkShape, hitMod(trigMarked))
	e := a.hitFight(t)
	a.castMark(t, e, 1, "Goblin")
	return a, e
}

func TestRN10_ThePublicMarkOfACurseIsOnTheCursedCreatureAlone(t *testing.T) {
	t.Parallel()
	a, e := markedGoblin(t)
	a.wantMarkRows(t, "cast", a.master, "the master", cardMark, cardMark)
	a.wantMarkRows(t, "cast", a.ana, "Ana", cardMark, labelMark)
	for who, u := range map[string]*user{"Caio": a.caio, "Bia": a.bia} {
		a.wantMarkRows(t, "cast", u, who, noMark, labelMark)
	}

	a.undoLast(t, e)
	for who, u := range map[string]*user{"the master": a.master, "Ana": a.ana, "Caio": a.caio} {
		a.wantMarkRows(t, "after the undo", u, who, noMark, noMark)
	}
}

// The extra damage of the marked hit and the end of the spell are told to the table as the spell's.
func TestRN10_TheTableReadsTheMarkedHitAndItsEndUnderTheSpellsName(t *testing.T) {
	t.Parallel()
	a, e := markedGoblin(t)
	a.rollDamage(t, a.strike(t, e, battleaxe, "Goblin", d20(19)), 3, 3)
	var named bool
	for _, part := range a.damageLine(t, a.caio, e).GetParts() {
		named = named || part.GetLabelPt() == "Marca de Nanquim"
	}
	if !named {
		t.Errorf("another player reads the damage %v, want a part named by the spell", a.damageLine(t, a.caio, e))
	}
	a.dropConcentration(t, e)
	for who, u := range map[string]*user{"the master": a.master, "Ana": a.ana, "Caio": a.caio} {
		if a.endedLine(t, u, e) == nil {
			t.Errorf("%s reads no ending line", who)
		}
	}
}

func TestTheMarkAndTheCastersRowEndWithTheConcentration(t *testing.T) {
	t.Parallel()
	a, e := markedGoblin(t)
	a.wantMarkRows(t, "cast", a.master, "the master", cardMark, cardMark)
	if _, err := a.ana.combat.EndConcentration(t.Context(), connect.NewRequest(&playv1.EndConcentrationRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Pensantus"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("EndConcentration() error = %v", err)
	}
	for who, u := range map[string]*user{"the master": a.master, "Ana": a.ana, "Caio": a.caio} {
		a.wantMarkRows(t, "concentration ended", u, who, noMark, noMark)
	}
}

func TestRN10_NoPlayerReadsTheMarkOfAHiddenTarget(t *testing.T) {
	t.Parallel()
	a, e := markedGoblin(t)
	hideAgain(t, a, e, "Goblin")
	a.wantMarkRows(t, "hidden", a.master, "the master", cardMark, cardMark)
	a.wantMarkRows(t, "hidden", a.ana, "Ana", cardMark, noMark)
	for who, u := range map[string]*user{"Caio": a.caio, "Bia": a.bia} {
		a.wantMarkRows(t, "hidden", u, who, noMark, noMark)
	}
}
