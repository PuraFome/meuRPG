package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Who reads the two rows of a spell that marks one creature: the mark, which is public, is on the marked creature
// alone; the caster's own row is the master's and the caster's player's. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

// markRows are the spell's effects u reads on the combatant.
func (a *armed) markRows(t *testing.T, u *user, label string) []*playv1.LastingEffect {
	t.Helper()
	var out []*playv1.LastingEffect
	for _, c := range a.get(t, u).GetCombatants() {
		if c.GetLabel() != label {
			continue
		}
		for _, ef := range c.GetEffects() {
			if ef.GetSourceKey() == tableMark {
				out = append(out, ef)
			}
		}
	}
	return out
}

// wantMarkRows checks how many of the spell's rows each reader has on Pensantus and on the Goblin.
func (a *armed) wantMarkRows(t *testing.T, when string, u *user, who string, caster, target int) {
	t.Helper()
	if got := a.markRows(t, u, "Pensantus"); len(got) != caster {
		t.Errorf("%s: %s reads %d rows on the caster, want %d: %v", when, who, len(got), caster, got)
	}
	if got := a.markRows(t, u, "Goblin"); len(got) != target {
		t.Errorf("%s: %s reads %d rows on the target, want %d: %v", when, who, len(got), target, got)
	}
}

func TestRN10_ThePublicMarkOfACurseIsOnTheCursedCreatureAlone(t *testing.T) {
	t.Parallel()
	a := newHitCasters(t, markShape, hitMod(trigMarked))
	e := a.hitFight(t)
	a.castMark(t, e, 1, "Goblin")
	a.wantMarkRows(t, "cast", a.master, "the master", 1, 1)
	a.wantMarkRows(t, "cast", a.ana, "Ana", 1, 1)
	for who, u := range map[string]*user{"Caio": a.caio, "Bia": a.bia} {
		a.wantMarkRows(t, "cast", u, who, 0, 1)
		rows := a.markRows(t, u, "Goblin")
		if len(rows) == 1 && (rows[0].GetSourceNamePt() == "" || len(rows[0].GetModifiers()) != 0 || rows[0].GetMarkedCombatantId() != "") {
			t.Errorf("%s reads the mark %v, want the spell's name and nothing more", who, rows[0])
		}
	}

	a.undoLast(t, e)
	for who, u := range map[string]*user{"the master": a.master, "Ana": a.ana, "Caio": a.caio} {
		a.wantMarkRows(t, "after the undo", u, who, 0, 0)
	}
}

func TestTheMarkAndTheCastersRowEndWithTheConcentration(t *testing.T) {
	t.Parallel()
	a := newHitCasters(t, markShape, hitMod(trigMarked))
	e := a.hitFight(t)
	a.castMark(t, e, 1, "Goblin")
	a.wantMarkRows(t, "cast", a.master, "the master", 1, 1)
	if _, err := a.ana.combat.EndConcentration(t.Context(), connect.NewRequest(&playv1.EndConcentrationRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Pensantus"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("EndConcentration() error = %v", err)
	}
	for who, u := range map[string]*user{"the master": a.master, "Ana": a.ana, "Caio": a.caio} {
		a.wantMarkRows(t, "concentration ended", u, who, 0, 0)
	}
}

func TestRN10_NoPlayerReadsTheMarkOfAHiddenTarget(t *testing.T) {
	t.Parallel()
	a := newHitCasters(t, markShape, hitMod(trigMarked))
	e := a.hitFight(t)
	a.castMark(t, e, 1, "Goblin")
	hideAgain(t, a, e, "Goblin")
	a.wantMarkRows(t, "hidden", a.master, "the master", 1, 1)
	a.wantMarkRows(t, "hidden", a.ana, "Ana", 1, 0)
	for who, u := range map[string]*user{"Caio": a.caio, "Bia": a.bia} {
		a.wantMarkRows(t, "hidden", u, who, 0, 0)
	}
}
