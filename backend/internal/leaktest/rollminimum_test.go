package leaktest

import (
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The table's roll_minimum (#757): the number a d20 of an attack or a die of damage counted as, and the feature that did
// it, go with the face of the die. They are the roller's player's and the master's: another player reads nothing of the
// roll, so nothing of the minimum either, in the combat, in the log, in the answers or in the live stream. The roller and
// the master are the positive controls (checkCanariesAreReachable finds each canary in their answers).
//
// The world is the attack rolls': Toren, the paladin of Caio, holds the table feat that gives both minimums.

const (
	// minimumAttack is the number an attack d20 of 2 counts as; minimumDamage the number the dice of a Divine Smite count as.
	minimumAttack = 12
	minimumDamage = 7
	// Numbers that turn up all over an answer are searched in the fields that name them.
	// minimumShot is the number the d6 of Pensantus's shortbow counts as: a damage with no parts of its own.
	minimumShot        = 6
	kindMinimumShot    = "minimum-shot-counted"
	kindMinimumSrc     = "minimum-source"
	kindMinimumShotSrc = "minimum-shot-source"
	kindMinimumD20     = "minimum-d20-counted"
	kindMinimumDamage  = "minimum-damage-counted"

	// The floors of the other rolls: Toren's grapple (a check) counts a 2 as minimumContest, Pensantus's initiative d20 of 10
	// as minimumInitiative, and the d20 of his saving throw against a trap as minimumSave.
	minimumContest    = 16
	minimumInitiative = 18
	minimumSave       = 15
	kindContestD20    = "minimum-contest-counted"
	kindContestSrc    = "minimum-contest-source"
	kindInitiativeD20 = "minimum-initiative-counted"
	kindInitiativeSrc = "minimum-initiative-source"
	kindSaveD20       = "minimum-save-counted"
	kindSaveSrc       = "minimum-save-source"

	// The names of the five feats, which the rolls name to the roller's player and the master (the *_name fields).
	nameAttackFeat, nameShotFeat, nameContestFeat, nameInitiativeFeat, nameSaveFeat = "Piso da Mesa", "Piso do Arco", "Piso da Disputa", "Piso da Iniciativa", "Piso da Salvacao"
)

// gift gives a character a table feat with one minimum for one kind of roll and returns the feat's key.
func (rt *rollsTable) gift(who **charactersv1.Character, name, roll string, value string) string {
	ctx := rt.t.Context()
	entry := must(rt.master.table.CreateTableEntry(ctx, rq(&rulesv1.CreateTableEntryRequest{
		CampaignId: rt.campaign, Body: &rulesv1.CreateTableEntryRequest_TableFeat{TableFeat: &rulesv1.TableFeat{
			NamePt: name, DescPt: []string{"Um talento da mesa."},
			Effects: []*rulesv1.TableEffect{{Type: "roll_minimum", Rolls: []string{roll}, Value: value}},
		}},
	}))).GetEntry()
	sheet := (*who).GetSheet()
	sheet.GetFull().FeatKeys = append(sheet.GetFull().GetFeatKeys(), entry.GetKey())
	*who = must(rt.master.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: rt.campaign, CharacterId: (*who).GetId(), Revision: (*who).GetRevision(), Name: (*who).GetName(), Sheet: sheet,
	}))).GetCharacter()
	return entry.GetKey()
}

// minimumFeat gives Toren the table feat with a minimum for the attack d20 and one for the dice of damage, and returns its key.
func (rt *rollsTable) minimumFeat() string {
	ctx := rt.t.Context()
	entry := must(rt.master.table.CreateTableEntry(ctx, rq(&rulesv1.CreateTableEntryRequest{
		CampaignId: rt.campaign, Body: &rulesv1.CreateTableEntryRequest_TableFeat{TableFeat: &rulesv1.TableFeat{
			NamePt: nameAttackFeat, DescPt: []string{"Um talento da mesa."},
			Effects: []*rulesv1.TableEffect{
				{Type: "roll_minimum", Rolls: []string{"attack"}, Value: "12"},
				{Type: "roll_minimum", Rolls: []string{"damage"}, Value: "7"},
			},
		}},
	}))).GetEntry()
	sheet := rt.toren.GetSheet()
	sheet.GetFull().FeatKeys = append(sheet.GetFull().GetFeatKeys(), entry.GetKey())
	rt.toren = must(rt.master.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: rt.campaign, CharacterId: rt.toren.GetId(), Revision: rt.toren.GetRevision(), Name: rt.toren.GetName(), Sheet: sheet,
	}))).GetCharacter()
	return entry.GetKey()
}

// shotFeat gives Pensantus, Ana's barbarian, a feat with a minimum for the dice of damage and returns its key.
func (rt *rollsTable) shotFeat() string {
	ctx := rt.t.Context()
	entry := must(rt.master.table.CreateTableEntry(ctx, rq(&rulesv1.CreateTableEntryRequest{
		CampaignId: rt.campaign, Body: &rulesv1.CreateTableEntryRequest_TableFeat{TableFeat: &rulesv1.TableFeat{
			NamePt: nameShotFeat, DescPt: []string{"Um talento da mesa."},
			Effects: []*rulesv1.TableEffect{{Type: "roll_minimum", Rolls: []string{"damage"}, Value: "6"}},
		}},
	}))).GetEntry()
	sheet := rt.pens.GetSheet()
	sheet.GetFull().FeatKeys = append(sheet.GetFull().GetFeatKeys(), entry.GetKey())
	rt.pens = must(rt.master.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: rt.campaign, CharacterId: rt.pens.GetId(), Revision: rt.pens.GetRevision(), Name: rt.pens.GetName(), Sheet: sheet,
	}))).GetCharacter()
	return entry.GetKey()
}

// minimumScenario is what the steps of TestRollMinimumReachesOnlyWhoMayReadIt share: the table, the keys of the five feats and
// the streams watched from the first turn.
type minimumScenario struct {
	rt                                                    *rollsTable
	feat, shotFeat, contestFeat, initiativeFeat, saveFeat string
	watchers                                              map[*person]*streamWatcher
}

// addCanaries registers the needles of the feats' keys and names and of the numbers the minimums counted.
func (s *minimumScenario) addCanaries() {
	rt := s.rt
	w, ana, caio := rt.world, rt.ana, rt.caio
	w.secrets.add(&canary{needle: s.feat, kind: kindMinimumSrc, readers: names([]*person{caio})})
	for _, n := range []struct {
		needle string
		reader *person
	}{{nameAttackFeat, caio}, {nameShotFeat, ana}, {nameContestFeat, caio}, {nameInitiativeFeat, ana}, {nameSaveFeat, ana}} {
		w.secrets.add(&canary{needle: n.needle, kind: "minimum-name-" + n.needle, readers: names([]*person{n.reader})})
	}
	w.secrets.add(&canary{needle: "12", kind: kindMinimumD20, numeric: true, value: minimumAttack, fields: []string{"treated_as"}, readers: names([]*person{caio})})
	w.secrets.add(&canary{needle: "7", kind: kindMinimumDamage, numeric: true, value: minimumDamage, fields: []string{"counted_as"}, readers: names([]*person{caio})})
	w.secrets.add(&canary{needle: s.shotFeat, kind: kindMinimumShotSrc, readers: names([]*person{ana})})
	w.secrets.add(&canary{needle: "6", kind: kindMinimumShot, numeric: true, value: minimumShot, fields: []string{"counted_as"}, readers: names([]*person{ana})})
	for _, label := range []string{labelToren, labelPens, "Esqueleto", "Arbusto", "Bandido", "Lobo"} {
		w.secrets.id("minimum-combatant", rt.ids[label], ana, caio)
	}
	w.secrets.add(&canary{needle: s.contestFeat, kind: kindContestSrc, readers: names([]*person{caio})})
	w.secrets.add(&canary{needle: "16", kind: kindContestD20, numeric: true, value: minimumContest, fields: []string{"treated_as"}, readers: names([]*person{caio})})
	w.secrets.add(&canary{needle: s.initiativeFeat, kind: kindInitiativeSrc, readers: names([]*person{ana})})
	w.secrets.add(&canary{needle: "18", kind: kindInitiativeD20, numeric: true, value: minimumInitiative, fields: []string{"treated_as"}, readers: names([]*person{ana})})
	w.secrets.add(&canary{needle: s.saveFeat, kind: kindSaveSrc, readers: names([]*person{ana})})
	w.secrets.add(&canary{needle: "15", kind: kindSaveD20, numeric: true, value: minimumSave, fields: []string{"treated_as"}, readers: names([]*person{ana})})
}

// initiativeStep is step 0: Pensantus's initiative d20 shows a 10 and counts as 18: the master's and his player's; Caio reads
// none of it.
func (s *minimumScenario) initiativeStep(t *testing.T) {
	t.Helper()
	rt := s.rt
	for who, p := range map[string]*person{"the master": rt.master, "Ana": rt.ana} {
		c := rt.combatantOf(p, labelPens)
		if c.GetInitiativeTreatedAs() != minimumInitiative || c.GetInitiativeTreatedAsSource() != s.initiativeFeat || c.GetInitiativeTreatedAsSourceName() != nameInitiativeFeat {
			t.Errorf("%s reads Pensantus's initiative counted as %d by %q, want %d by the feat (the positive control)", who, c.GetInitiativeTreatedAs(), c.GetInitiativeTreatedAsSource(), minimumInitiative)
		}
	}
	if c := rt.combatantOf(rt.caio, labelPens); c.InitiativeTreatedAs != nil || c.GetInitiativeTreatedAsSource() != "" || c.GetInitiativeTreatedAsSourceName() != "" {
		t.Errorf("Caio reads Pensantus's initiative counted as %d by %q, want nothing of another player's roll", c.GetInitiativeTreatedAs(), c.GetInitiativeTreatedAsSource())
	}
}

// attackStep is step 1: Toren's attack shows a 2, which counts as 12 and hits the skeleton: the d20 counted is the roller's
// and the master's. It returns the attack's answer.
func (s *minimumScenario) attackStep(t *testing.T) *playv1.RollAttackResponse {
	t.Helper()
	rt := s.rt
	hit := rt.mustAttack(rt.caio, labelToren, dagger, "Esqueleto", []int32{2}, nil)
	roll := hit.GetRoll().GetD20()
	if hit.GetPendingDamage() == nil || roll.GetTreatedAs() != minimumAttack || roll.GetTreatedAsSource() != s.feat || roll.GetTreatedAsSourceName() != nameAttackFeat {
		t.Fatalf("Toren's attack = %v, want the 2 counted as %d by the feat, and a hit", hit.GetRoll(), minimumAttack)
	}
	rt.ask(t, "the attack counted the minimum")
	s.attackLogAudit(t)
	s.attackLogAnaAudit(t)
	return hit
}

// attackLogAudit checks that the master and Caio read the d20 counted, with its source, in the log.
func (s *minimumScenario) attackLogAudit(t *testing.T) {
	t.Helper()
	rt := s.rt
	for who, p := range map[string]*person{"the master": rt.master, "Caio": rt.caio} {
		lines := rt.attackLines(p, "Esqueleto")
		if len(lines) != 1 || lines[0].GetAttackRoll().GetTreatedAs() != minimumAttack || lines[0].GetAttackRoll().GetTreatedAsSource() != s.feat || lines[0].GetAttackRoll().GetTreatedAsSourceName() != nameAttackFeat {
			t.Errorf("%s reads %v, want the d20 counted as %d by the feat in the log (the positive control)", who, lines, minimumAttack)
		}
	}
}

// attackLogAnaAudit checks that Ana reads nothing of the d20 counted.
func (s *minimumScenario) attackLogAnaAudit(t *testing.T) {
	t.Helper()
	for _, en := range s.rt.attackLines(s.rt.ana, "Esqueleto") {
		if en.GetAttackRoll() != nil && (en.GetAttackRoll().TreatedAs != nil || en.GetAttackRoll().GetTreatedAsSource() != "" || en.GetAttackRoll().GetTreatedAsSourceName() != "") {
			t.Errorf("Ana reads the d20 counted as %v by %q, want nothing of another player's roll", en.GetAttackRoll().GetTreatedAs(), en.GetAttackRoll().GetTreatedAsSource())
		}
	}
}

// smiteStep is step 2: the damage is a Divine Smite: the weapon's d4 shows a 1 and counts as its highest face, the smite's d8
// dice and the extra die (against an undead, so it counts) show 1 and count as the minimum.
func (s *minimumScenario) smiteStep(t *testing.T, hit *playv1.RollAttackResponse) {
	t.Helper()
	rt := s.rt
	rt.dice.ScriptFor(t, 4, 1)
	rt.dice.ScriptFor(t, 8, 1, 1, 1)
	rt.damage(rt.caio, hit.GetPendingDamage().GetId(), func(r *playv1.RollDamageRequest) {
		r.ExtrasChosen = true
		r.SelectedExtras = []*playv1.SelectedExtra{{Key: "divine-smite", SlotLevel: 1}}
		r.Roll = &playv1.RollDamageRequest_RollInApp{RollInApp: true}
	})
	rt.ask(t, "the damage counted the minimum")
	s.smiteLogAudit(t)
	s.smiteLogAnaAudit(t)
}

// smiteLogAudit checks that the master and Caio read the smite's dice counted, with their source, in the log.
func (s *minimumScenario) smiteLogAudit(t *testing.T) {
	t.Helper()
	rt := s.rt
	for who, p := range map[string]*person{"the master": rt.master, "Caio": rt.caio} {
		lines := rt.attackLines(p, "Esqueleto")
		var smite *playv1.DamagePartRoll
		if len(lines) == 1 {
			for _, pr := range lines[0].GetDamage().GetParts() {
				if pr.GetPartKey() == "divine-smite" {
					smite = pr
				}
			}
		}
		if smite == nil || len(smite.GetCountedDice()) != 2 || smite.GetCountedDice()[0].GetCountedAs() != minimumDamage || smite.GetCountedDice()[0].GetSourceKey() != s.feat || smite.GetCountedDice()[0].GetSourceName() != nameAttackFeat {
			t.Errorf("%s reads the smite %v, want its dice counted as %d by the feat in the log (the positive control)", who, smite, minimumDamage)
		}
	}
}

// smiteLogAnaAudit checks that Ana reads no part of the damage.
func (s *minimumScenario) smiteLogAnaAudit(t *testing.T) {
	t.Helper()
	for _, en := range s.rt.attackLines(s.rt.ana, "Esqueleto") {
		if len(en.GetDamage().GetParts()) != 0 {
			t.Errorf("Ana reads the parts %v, want nothing of another player's damage", partLines(en))
		}
	}
}

// shotStep is step 3: Pensantus's shortbow has no parts: the d6 shows a 1 and counts as 6. The plain roll's counted die is
// Ana's (the roller) and the master's, in the answer, the pending damage and the log; Caio reads none of it.
func (s *minimumScenario) shotStep(t *testing.T) {
	t.Helper()
	rt := s.rt
	rt.endTurn(rt.caio)
	rt.toTurn(labelPens)
	shot := rt.mustAttack(rt.ana, labelPens, shortbow, "Bandido", []int32{15, 15}, nil)
	if shot.GetPendingDamage() == nil {
		t.Fatalf("Pensantus's shot = %v, want a hit", shot.GetRoll())
	}
	rt.dice.ScriptFor(t, 6, 1)
	dealt := rt.damage(rt.ana, shot.GetPendingDamage().GetId(), func(r *playv1.RollDamageRequest) { r.Roll = &playv1.RollDamageRequest_RollInApp{RollInApp: true} }).GetPendingDamage()
	counted := dealt.GetRoll().GetCountedDice()
	if len(counted) != 1 || counted[0].GetCountedAs() != minimumShot || counted[0].GetSourceKey() != s.shotFeat || counted[0].GetSourceName() != nameShotFeat {
		t.Fatalf("Ana's damage = %v, want the 1 counted as %d by her feat", dealt.GetRoll(), minimumShot)
	}
	rt.ask(t, "the shot counted the minimum")
	s.shotLogAudit(t)
	s.shotLogCaioAudit(t)
}

// shotLogAudit checks that the master and Ana read the shot's counted die, with its source, in the log.
func (s *minimumScenario) shotLogAudit(t *testing.T) {
	t.Helper()
	rt := s.rt
	for who, p := range map[string]*person{"the master": rt.master, "Ana": rt.ana} {
		lines := rt.attackLines(p, "Bandido")
		var roll *playv1.DiceRoll
		for _, en := range lines {
			if en.GetDamage().GetRoll() != nil && en.GetActorId() == rt.ids[labelPens] {
				roll = en.GetDamage().GetRoll()
			}
		}
		if roll == nil || len(roll.GetCountedDice()) != 1 || roll.GetCountedDice()[0].GetSourceKey() != s.shotFeat || roll.GetCountedDice()[0].GetSourceName() != nameShotFeat {
			t.Errorf("%s reads the shot's roll %v, want the counted die with its source in the log (the positive control)", who, roll)
		}
	}
}

// shotLogCaioAudit checks that Caio reads no counted die of the shot.
func (s *minimumScenario) shotLogCaioAudit(t *testing.T) {
	t.Helper()
	rt := s.rt
	for _, en := range rt.attackLines(rt.caio, "Bandido") {
		if en.GetActorId() == rt.ids[labelPens] && len(en.GetDamage().GetRoll().GetCountedDice()) != 0 {
			t.Errorf("Caio reads the counted dice %v of another player's shot, want none", en.GetDamage().GetRoll().GetCountedDice())
		}
	}
}

// trapSave is the save of Pensantus in the trap line of the log, as p reads it.
func (s *minimumScenario) trapSave(p *person) *playv1.TrapSaveRoll {
	var save *playv1.TrapSaveRoll
	for _, r := range s.rt.logOf(p).GetRounds() {
		for _, en := range r.GetEntries() {
			for _, c := range en.GetTrap().GetCaught() {
				if c.GetTargetLabel() == labelPens {
					save = c.GetSave()
				}
			}
		}
	}
	return save
}

// trapStep is step 4: the master fires a trap at Pensantus: the d20 of his saving throw shows a 2 and counts as 15. The save is
// his player's and the master's, in the log; Caio reads the outcome alone.
func (s *minimumScenario) trapStep(t *testing.T) {
	t.Helper()
	rt := s.rt
	w, m := rt.world, rt.master
	trap := rt.point(rt.fogMap, mapsv1.MapPointKind_MAP_POINT_KIND_TRAP, "Fosso", "Um fosso.", 10, 12, func(r *mapsv1.CreateMapPointRequest) { r.Trap = rt.trapSpec() })
	w.dice.ScriptFor(t, 20, 2)
	must(m.play.FireTrap(t.Context(), rq(&playv1.FireTrapRequest{
		CampaignId: w.campaign, MapId: w.fogMap, PointId: trap.GetId(), TargetIds: []string{rt.ids[labelPens]}, IdempotencyKey: newKey(),
	})))
	rt.ask(t, "the trap save counted the minimum")
	for who, p := range map[string]*person{"the master": m, "Ana": rt.ana} {
		if roll := s.trapSave(p).GetRoll(); roll.GetTreatedAs() != minimumSave || roll.GetTreatedAsSource() != s.saveFeat || roll.GetTreatedAsSourceName() != nameSaveFeat {
			t.Errorf("%s reads the save %v, want the 2 counted as %d by the feat (the positive control)", who, s.trapSave(p), minimumSave)
		}
	}
	if save := s.trapSave(rt.caio); save == nil || save.GetRoll() != nil {
		t.Errorf("Caio reads the save %v, want the outcome alone", save)
	}
}

// grappleFaces is a check of one face of the d20.
func grappleFaces(f int32) *playv1.CheckRollInput {
	return &playv1.CheckRollInput{Roll: &playv1.CheckRollInput_D20Faces{D20Faces: &playv1.D20Faces{Faces: []int32{f}}}}
}

// contestOf is the contest of the id in the state of the contests as p reads it, or nil.
func (s *minimumScenario) contestOf(t *testing.T, p *person, id string) *playv1.ContestView {
	t.Helper()
	w := s.rt.world
	for _, c := range must(p.contests.GetContestState(t.Context(), rq(&playv1.GetContestStateRequest{CampaignId: w.campaign, EncounterId: s.rt.encounter.GetId()}))).GetContests() {
		if c.GetId() == id {
			return c
		}
	}
	return nil
}

// contestStep is step 5: Toren grapples Pensantus on the next round: the Athletics d20 of the grappler shows a 2 and counts as
// 16, and Pensantus's shows a 1 and counts as 18 (the same table minimum as his initiative). Each is its roller's and the
// master's: the other player is a party to the contest and reads the outcome, and none of the dice. It returns the contest's id.
func (s *minimumScenario) contestStep(t *testing.T) string {
	t.Helper()
	rt := s.rt
	w, m, caio, ana := rt.world, rt.master, rt.caio, rt.ana
	rt.endTurn(ana)
	rt.toTurn(labelToren)
	must(m.combat.MoveCombatant(t.Context(), rq(&playv1.MoveCombatantRequest{CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[labelPens], IdempotencyKey: newKey(), Col: 4, Row: 4, Forced: true})))
	started := must(caio.contests.StartContest(t.Context(), rq(&playv1.StartContestRequest{
		CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), IdempotencyKey: newKey(), InitiatorId: rt.ids[labelToren], TargetId: rt.ids[labelPens],
		Purpose: playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE, Roll: grappleFaces(2),
	}))).GetContest()
	if roll := started.GetInitiatorRoll(); roll.GetTreatedAs() != minimumContest || roll.GetTreatedAsSource() != s.contestFeat || roll.GetTreatedAsSourceName() != nameContestFeat {
		t.Fatalf("Toren's grapple = %v, want the 2 counted as %d by the feat", started.GetInitiatorRoll(), minimumContest)
	}
	rt.ask(t, "the contest waits for the defender")
	s.contestWaitingAudit(t, started.GetId())
	must(ana.contests.RespondContest(t.Context(), rq(&playv1.RespondContestRequest{
		CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), IdempotencyKey: newKey(), ContestId: started.GetId(),
		Skill: playv1.ContestSkill_CONTEST_SKILL_ATHLETICS, Roll: grappleFaces(1),
	})))
	rt.ask(t, "the contest is settled")
	s.contestSettledAudit(t, started.GetId())
	return started.GetId()
}

// contestWaitingAudit checks who reads the grappler's roll while the contest waits for the defender.
func (s *minimumScenario) contestWaitingAudit(t *testing.T, id string) {
	t.Helper()
	rt := s.rt
	for who, p := range map[string]*person{"the master": rt.master, "Caio": rt.caio} {
		if roll := s.contestOf(t, p, id).GetInitiatorRoll(); roll.GetTreatedAs() != minimumContest || roll.GetTreatedAsSource() != s.contestFeat || roll.GetTreatedAsSourceName() != nameContestFeat {
			t.Errorf("%s reads the contest %v, want the grappler's 2 counted as %d by the feat (the positive control)", who, s.contestOf(t, p, id), minimumContest)
		}
	}
	if v := s.contestOf(t, rt.ana, id); v == nil || v.GetInitiatorRoll() != nil {
		t.Errorf("Ana reads the contest %v, want a party to it that reads the outcome and not the grappler's roll", v)
	}
}

// contestSettledAudit checks who reads the defender's roll once the contest is settled.
func (s *minimumScenario) contestSettledAudit(t *testing.T, id string) {
	t.Helper()
	rt := s.rt
	for who, p := range map[string]*person{"the master": rt.master, "Ana": rt.ana} {
		if roll := s.contestOf(t, p, id).GetDefenderRoll(); roll.GetTreatedAs() != minimumInitiative || roll.GetTreatedAsSource() != s.initiativeFeat || roll.GetTreatedAsSourceName() != nameInitiativeFeat {
			t.Errorf("%s reads the contest %v, want the defender's 1 counted as %d by the feat (the positive control)", who, s.contestOf(t, p, id), minimumInitiative)
		}
	}
	if v := s.contestOf(t, rt.caio, id); v == nil || v.GetDefenderRoll() != nil {
		t.Errorf("Caio reads the contest %v, want the outcome and not the defender's roll", v)
	}
}

// retireStep is step 6: the master retires the attack's feat and the grapple's: the rolls keep their keys and name nothing, to
// the roller and to the master alike (RN-23).
func (s *minimumScenario) retireStep(t *testing.T, contestID string) {
	t.Helper()
	rt := s.rt
	w, m, caio := rt.world, rt.master, rt.caio
	must(m.table.ArchiveTableEntry(t.Context(), rq(&rulesv1.ArchiveTableEntryRequest{CampaignId: w.campaign, Key: s.feat})))
	must(m.table.ArchiveTableEntry(t.Context(), rq(&rulesv1.ArchiveTableEntryRequest{CampaignId: w.campaign, Key: s.contestFeat})))
	rt.ask(t, "the feats were retired")
	for who, p := range map[string]*person{"the master": m, "Caio": caio} {
		lines := rt.attackLines(p, "Esqueleto")
		if len(lines) != 1 || lines[0].GetAttackRoll().GetTreatedAsSource() != s.feat || lines[0].GetAttackRoll().GetTreatedAsSourceName() != "" {
			t.Errorf("%s reads %v after the feat was retired, want the key kept and no name", who, lines)
		}
		if roll := s.contestOf(t, p, contestID).GetInitiatorRoll(); roll.GetTreatedAsSource() != s.contestFeat || roll.GetTreatedAsSourceName() != "" {
			t.Errorf("%s reads the grapple %v after the feat was retired, want the key kept and no name", who, roll)
		}
	}
}

// endStep is the end: the stream told the master and the roller of the steps, and carried none of the minimum to Ana.
func (s *minimumScenario) endStep(t *testing.T) {
	t.Helper()
	rt := s.rt
	w, m := rt.world, rt.master
	must(m.combat.EndEncounter(t.Context(), rq(&playv1.EndEncounterRequest{CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), IdempotencyKey: newKey()})))
	must(m.play.EndGameSession(t.Context(), rq(&playv1.EndGameSessionRequest{CampaignId: w.campaign, GameSessionId: w.session})))
	for p, sw := range s.watchers {
		select {
		case <-sw.done:
		case <-time.After(30 * time.Second):
			t.Fatalf("%s's stream did not end with the session", p.name)
		}
		s.streamAudit(t, p, sw)
	}
}

// streamAudit keeps the events of p's stream and checks that every player but the master reads no leak in them.
func (s *minimumScenario) streamAudit(t *testing.T, p *person, sw *streamWatcher) {
	t.Helper()
	rt := s.rt
	for _, ev := range sw.events {
		body, err := protojson.Marshal(ev)
		if err != nil {
			t.Fatalf("marshal an event: %v", err)
		}
		r := reply{status: 200, body: body, msg: ev}
		rt.got.keep(p, r)
		if p == rt.master {
			continue
		}
		for _, f := range rt.world.inspect(p, r, nil) {
			t.Errorf("%s: event %s: %s\n\tevent: %s", p.name, eventCase(ev), f, shorten(body))
		}
	}
}

func TestRollMinimumReachesOnlyWhoMayReadIt(t *testing.T) {
	var s minimumScenario
	s.rt = newRollsTableOf(t, true, true, func(rt *rollsTable) {
		s.feat, s.shotFeat = rt.minimumFeat(), rt.shotFeat()
		s.contestFeat = rt.gift(&rt.toren, nameContestFeat, "check", "16")
		s.initiativeFeat = rt.gift(&rt.pens, nameInitiativeFeat, "check", "18")
		s.saveFeat = rt.gift(&rt.pens, nameSaveFeat, "save", "15")
	})
	rt := s.rt
	w, m, caio, ana := rt.world, rt.master, rt.caio, rt.ana
	rt.buildRows()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	s.addCanaries()
	rt.rows = append(rt.rows, read{
		procedure: playv1connect.ContestServiceGetContestStateProcedure, allow: members,
		req: func(w *world) proto.Message {
			return &playv1.GetContestStateRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId()}
		},
	})
	s.watchers = map[*person]*streamWatcher{m: w.watchStream(m), ana: w.watchStream(ana), caio: w.watchStream(caio)}
	rt.toTurn(labelToren)
	rt.ask(t, "the combat begins")

	s.initiativeStep(t)
	hit := s.attackStep(t)
	s.smiteStep(t, hit)
	s.shotStep(t)
	s.trapStep(t)
	contestID := s.contestStep(t)
	s.retireStep(t, contestID)
	s.endStep(t)
	t.Run("canaries are reachable", func(t *testing.T) { checkCanariesAreReachable(t, w, rt.got) })
}
