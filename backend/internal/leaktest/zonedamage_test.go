package leaktest

import (
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The line of a zone's damage that waits for its roll (#1624, awaits_roll): Ana's druid puts Spike Growth over the
// goblin, which walks two squares inside it (4d4). Ana is the caster's player, Caio another player; the table screen
// writes no line of an effect.

var anaDruid = anaHero{class: "class:druid", level: 5, spells: []string{"spell:spike-growth"}}

// spikesOverTheFoe casts the spikes as Ana, hides the goblin when asked, and walks it through them on its turn.
func spikesOverTheFoe(t *testing.T, hidden bool) *zoneTable {
	t.Helper()
	z := newZoneTableAs(t, nil, anaDruid)
	ctx := t.Context()
	z.untilTurn(z.wizardC)
	z.cast(z.ana, z.wizardC, "spell:spike-growth", 2, foeCol+3, foeRow)
	z.untilTurn(z.foeC)
	if hidden {
		must(z.master.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{
			CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.foeC, IdempotencyKey: newKey(), Hidden: true,
		})))
	}
	must(z.master.combat.MoveCombatant(ctx, rq(&playv1.MoveCombatantRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.foeC, IdempotencyKey: newKey(), Col: foeCol + 2, Row: foeRow,
	})))
	return z
}

// damageLines are the DAMAGE lines of effects in the person's log.
func (z *zoneTable) damageLines(p *person) []*playv1.CombatLogEffect {
	res := must(p.combat.ListCombatLog(z.t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()})))
	var out []*playv1.CombatLogEffect
	for _, r := range res.GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetEffect().GetChange() == playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_DAMAGE {
				out = append(out, en.GetEffect())
			}
		}
	}
	return out
}

// openDamages are the damages the person reads waiting on Ana's caster.
func (z *zoneTable) openDamages(p *person) []*playv1.PendingDamage {
	return must(p.combat.GetTurnOptions(z.t.Context(), rq(&playv1.GetTurnOptionsRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.wizardC,
	}))).GetPendingDamages()
}

func (z *zoneTable) rollAs(p *person, pendingID string) {
	must(p.combat.RollDamage(z.t.Context(), rq(&playv1.RollDamageRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), PendingDamageId: pendingID, IdempotencyKey: newKey(),
		Roll: &playv1.RollDamageRequest_RollInApp{RollInApp: true},
	})))
}

// noEffectOnTheScreen checks the table screen: its log is read (the walk is on it, or the hidden creature's is not) and
// says nothing of the spikes' damage.
func (z *zoneTable) noEffectOnTheScreen(t *testing.T, step string) {
	t.Helper()
	res := must(z.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: z.campaign})))
	combat := res.GetStage().GetCombat()
	if len(combat.GetOrder()) == 0 {
		t.Fatalf("%s: the table screen shows no combat, so the scan proves nothing: %v", step, res.GetStage())
	}
	for _, line := range combat.GetLog() {
		if strings.Contains(line, "de dano") || strings.Contains(line, "rolado") {
			t.Errorf("%s: the table screen says %q", step, line)
		}
	}
}

// wantDamageLine checks the one DAMAGE line of each person.
func (z *zoneTable) wantDamageLine(t *testing.T, step string, awaits bool, people ...*person) int32 {
	t.Helper()
	var amount int32
	for i, p := range people {
		lines := z.damageLines(p)
		if len(lines) != 1 {
			t.Fatalf("%s: %s reads %d damage lines, want 1: %v", step, p.name, len(lines), lines)
		}
		l := lines[0]
		if l.GetAwaitsRoll() != awaits || (l.GetAmount() == 0) != awaits {
			t.Errorf("%s: %s reads awaits_roll %v and amount %d, want waiting = %v", step, p.name, l.GetAwaitsRoll(), l.GetAmount(), awaits)
		}
		if i > 0 && l.GetAmount() != amount {
			t.Errorf("%s: %s reads the amount %d, the first reader %d", step, p.name, l.GetAmount(), amount)
		}
		amount = l.GetAmount()
	}
	return amount
}

func TestAZonesWaitingDamageLineReachesWhoReadsTheLine(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	z := spikesOverTheFoe(t, false)
	z.chooseScreen(t, 0, false, playv1.TableScreenKind_TABLE_SCREEN_KIND_COMBAT)
	z.wantDamageLine(t, "before the roll", true, z.master, z.ana, z.caio)
	z.noEffectOnTheScreen(t, "before the roll")

	open := z.openDamages(z.ana)
	if len(open) != 1 {
		t.Fatalf("Ana reads the damages %v, want the one of her spikes", open)
	}
	if got := z.openDamages(z.master); len(got) != 1 {
		t.Fatalf("the master reads the damages %v, want one", got)
	}
	z.rollAs(z.ana, open[0].GetId())
	z.wantDamageLine(t, "after the roll", false, z.master, z.ana, z.caio)
	z.noEffectOnTheScreen(t, "after the roll")
}

func TestAHiddenTargetsWaitingZoneDamageReachesNoPlayer(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	z := spikesOverTheFoe(t, true)
	z.chooseScreen(t, 0, false, playv1.TableScreenKind_TABLE_SCREEN_KIND_COMBAT)
	unseen := func(step string) {
		for _, p := range []*person{z.ana, z.caio} {
			if lines := z.damageLines(p); len(lines) != 0 {
				t.Errorf("%s: %s reads the damage lines %v of a hidden creature", step, p.name, lines)
			}
		}
		if got := z.openDamages(z.ana); len(got) != 0 {
			t.Errorf("%s: Ana reads the damages %v on a hidden creature", step, got)
		}
		z.noEffectOnTheScreen(t, step)
	}
	unseen("waiting")
	open := z.openDamages(z.master)
	if len(open) != 1 {
		t.Fatalf("the master reads the damages %v, want one, so the scan proves nothing", open)
	}
	z.wantDamageLine(t, "the master, waiting", true, z.master)
	z.rollAs(z.master, open[0].GetId())
	unseen("rolled")
	z.wantDamageLine(t, "the master, rolled", false, z.master)
}
