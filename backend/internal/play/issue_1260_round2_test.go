package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// Why an option is off is read from who acts: the master, whose rows stay pressable, reads it too. These tests need the
// database (MEURPG_TEST_DATABASE_URL).

const reasonActionUsed = rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ACTION_USED

func TestIssue1260_TheMasterReadsWhyTheEscapeAndTheSpecialAttacksAreOff(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	c := a.arena(t, arenaPlan{at: map[string][2]int32{"Brisa": {5, 3}}})
	c.grappledByAttack(t, "Brisa", 16)
	c.advance(t, "Brisa")
	a.spendEconomyOf(t, "Brisa", true, false)

	o := c.readOptions(t, a.master, "Brisa")
	if st := o.GetContestState(); st.GetCanEscape() || st.GetEscapeReason().GetCode() != reasonActionUsed {
		t.Errorf("the master reads Brisa's escape as %v, want it off for ACTION_USED", st)
	}
	for _, kind := range []playv1.ContestAttackOptionKind{playv1.ContestAttackOptionKind_CONTEST_ATTACK_OPTION_KIND_GRAPPLE, playv1.ContestAttackOptionKind_CONTEST_ATTACK_OPTION_KIND_SHOVE} {
		if opt := grappleOption(o, kind); opt.GetEnabled() || opt.GetReason().GetCode() != reasonActionUsed {
			t.Errorf("the master reads Brisa's %v as %v, want it off for ACTION_USED", kind, opt)
		}
	}
}

func TestIssue1260_TheMasterReadsWhyTheGrappleManeuverIsOff(t *testing.T) {
	t.Parallel()
	m := newManeuverTable(t, "4")
	e := m.passTo(t, m.castersFight(t, 1), "Pensantus")
	m.spendEconomyOf(t, "Pensantus", false, true)

	grapple := grappleOption(m.mustOptions(t, m.master, e, "Pensantus"), playv1.ContestAttackOptionKind_CONTEST_ATTACK_OPTION_KIND_GRAPPLE)
	for _, o := range grapple.GetManeuvers() {
		if o.GetKey() == m.grip {
			if o.GetEnabled() || o.GetReason().GetCode() != rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_BONUS_ACTION_USED {
				t.Errorf("the master reads the grapple maneuver as %v, want it off for BONUS_ACTION_USED", o)
			}
			return
		}
	}
	t.Fatalf("the grapple %v does not list the grapple maneuver", grapple)
}

// Revivify names every rule it breaks: the spent action and, behind it, the bonus action spell limit.
func TestIssue1260_RevivifyPastTheActionAndTheBonusSpellLimitWarnsBoth(t *testing.T) {
	t.Parallel()
	a, e := newMortuaryWithout(t, "", healingWord)
	a.dies(t, e, "Toren", a.toren)
	e = a.passTo(t, a.get(t, a.master), "Ilaria")
	a.mustCast(t, a.ana, e, "Ilaria", healingWord, slotOfLevel(1), a.at(t, "Brisa"), noCastRoll)
	a.mustAttack(t, a.ana, e, "Ilaria", maceKey, "Goblin", d20(1))
	w := a.economyWarned(e, "Ilaria", ruleActionUsed, func(confirmed ...playv1.MasterRule) error {
		_, err := a.cast(t, a.master, e, "Ilaria", revivify, slotOfLevel(3), a.deadTarget(t, "Toren"), confirmingCast(withDiamonds, confirmed))
		return err
	})
	w.breaks = append(w.breaks, brk(ruleBonusSpellLimit, 0, ""))
	a.statesWarning(t, w)
}
