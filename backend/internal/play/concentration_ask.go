package play

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/vitalsdiff"
	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// Hit points the master takes by hand ask no concentration save by themselves, since the same hand also mends a mistake.
// The answer of the change says the DC, and the master asks the save with AskConcentrationSave, which opens the window a
// damage opens. The DC and the ask are the master's alone (RN-10).

// kept is the check as the event of its change keeps it.
func (k concentrationCheck) kept() vitalsdiff.Asked {
	return vitalsdiff.Asked{DC: k.dc, CastID: k.castID}
}

// concentratedCast is the cast outside a combat the character concentrates on, when there is one: a cast a combat holds is
// the combat's own concentration.
func concentratedCast(ctx context.Context, q *playdb.Queries, characterID string) (playdb.SpellCast, bool, error) {
	live, err := q.ListLiveSpellCastsOfCaster(ctx, characterID)
	if err != nil {
		return playdb.SpellCast{}, false, fmt.Errorf("list the caster's casts: %w", err)
	}
	i := slices.IndexFunc(live, func(r playdb.SpellCast) bool { return r.Concentrating && r.CarriedEncounterID == nil })
	if i < 0 {
		return playdb.SpellCast{}, false, nil
	}
	return live[i], true, nil
}

// concentrationAsked is what a change of a character's vitals made by hand (or by a trap) asks of a spell the character
// still concentrates on after it, read before the change's event is written: nothing at 0 hit points, where the
// concentration is over. It is the cast outside a combat, or else, when sessionID is set, the spell of the character's
// combatant in the open combat of that session, with no cast.
func (s *Service) concentrationAsked(ctx context.Context, q *playdb.Queries, sessionID string, before, after *playv1.CharacterVitals) (concentrationCheck, error) {
	dc := vitalsdiff.SaveDC(vitalsdiff.DamageTaken(before, after))
	if dc == 0 || after.GetHitPointsCurrent() == 0 {
		return concentrationCheck{}, nil
	}
	cast, found, err := concentratedCast(ctx, q, after.GetCharacterId())
	if err != nil || found {
		return concentrationCheck{castID: cast.ID, dc: dc}, err
	}
	if sessionID == "" {
		return concentrationCheck{}, nil
	}
	_, cs, _, err := openCombatants(ctx, q, sessionID)
	fights := slices.ContainsFunc(cs, func(c playdb.Combatant) bool {
		return c.Kind == kindPlayer && c.CharacterID == after.GetCharacterId() && c.ConcentrationSpell != nil
	})
	if err != nil || !fights {
		return concentrationCheck{}, err
	}
	return concentrationCheck{dc: dc}, nil
}

// askedAgain is what a retry of a change answers, from its event's payload: the same DC, and the cast only while the
// character still concentrates on it.
func askedAgain(ctx context.Context, q *playdb.Queries, characterID string, payload []byte) (concentrationCheck, error) {
	var was vitalsdiff.Asked
	if err := json.Unmarshal(payload, &was); err != nil {
		return concentrationCheck{}, fmt.Errorf("read the event payload: %w", err)
	}
	out := concentrationCheck{dc: was.DC}
	if was.CastID == "" {
		return out, nil
	}
	cast, found, err := concentratedCast(ctx, q, characterID)
	if found && cast.ID == was.CastID {
		out.castID = was.CastID
	}
	return out, err
}

// askedOfEvent is the DC the event of a change of a combatant's hit points keeps, for the first answer and for a retry's.
func askedOfEvent(res combatResult) int32 {
	if res.event != nil {
		return res.event.ConcentrationDC
	}
	ev, err := readEvent(res.payload)
	if err != nil {
		return 0 // never: this package wrote it
	}
	return ev.ConcentrationDC
}

// askCall is what AskConcentrationSave reads from its request, checked.
type askCall struct {
	m                       authz.Membership
	key, encID, combatantID string
	damage                  int32
}

// AskConcentrationSave implements playv1connect.CombatServiceHandler.
func (s *Service) AskConcentrationSave(
	ctx context.Context,
	req *connect.Request[playv1.AskConcentrationSaveRequest],
) (*connect.Response[playv1.AskConcentrationSaveResponse], error) {
	call, err := readAskCall(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	res, err := s.write(ctx, combatWrite{m: call.m, key: call.key, hash: idem.Hash(req.Msg), kind: eventConcentrationSaveAsked, encounterID: call.encID}, func(c *combatTx) (any, error) {
		return s.askConcentrationWrite(ctx, c, call)
	})
	if err != nil {
		return nil, s.dbError(ctx, "ask a concentration save", err)
	}
	ev := res.event
	if res.repeated {
		if stored, err := readEvent(res.payload); err == nil {
			ev = &stored
		}
	}
	rolled := ev != nil && ev.D20 != 0
	out, err := s.finish(ctx, call.m, res, func(ctx context.Context, d *encounterData) {
		read := res.released
		read.see(call.combatantID)
		s.publishReaders(ctx, call.m.CampaignID, d, read)
		s.publishLogChanged(ctx, call.m.CampaignID, d.enc.ID, rolled && !ev.Secret) // the line of a save that waits is the master's
	})
	if err != nil {
		return nil, err
	}
	answer := &playv1.AskConcentrationSaveResponse{Encounter: out}
	if rolled {
		result := concentrationResultOf(*ev)
		answer.Roll, answer.Kept = result.Save, &result.Kept
	}
	return connect.NewResponse(answer), nil
}

// readAskCall reads the request, refusing in this order: the caller, the keys, the ids, the damage.
func readAskCall(ctx context.Context, msg *playv1.AskConcentrationSaveRequest) (call askCall, err error) {
	if call.m, err = authz.RequireCampaignRole(ctx, msg.GetCampaignId(), authz.RoleMaster); err != nil {
		return call, err
	}
	if call.key, call.encID, err = parseCall(msg.GetIdempotencyKey(), msg.GetEncounterId()); err != nil {
		return call, err
	}
	if call.combatantID, err = parseCombatID(msg.GetCombatantId(), "combatant"); err != nil {
		return call, err
	}
	if call.damage = msg.GetDamage(); call.damage < 1 || call.damage > maxHitPointChange {
		return call, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("damage must be 1 to %d", maxHitPointChange))
	}
	return call, nil
}

// askConcentrationWrite is the transaction of AskConcentrationSave: it opens the window a damage opens and, for a
// combatant the master answers for, rolls it at once. It answers the event the write stores.
func (s *Service) askConcentrationWrite(ctx context.Context, c *combatTx, call askCall) (any, error) {
	target, err := askTarget(ctx, c, call)
	if err != nil {
		return nil, err
	}
	waits, err := s.saveWaits(ctx, c, target)
	if err != nil {
		return nil, err
	}
	// A save that waits on a hidden creature of the master's holds nothing; any other that waits opens a wait (waitToldToAll).
	quiet := waits && target.Hidden && target.Kind == kindNPC
	w, err := s.openConcentrationSave(ctx, c, target, windowTrigger{Taken: call.damage, Asked: true, Quiet: quiet})
	if err != nil {
		return nil, err
	}
	if waits && !quiet {
		c.released.waits = append(c.released.waits, w)
	}
	c.characterID = &target.CharacterID
	ev := actionEvent{
		Round: c.enc.Round, Secret: target.Hidden, Actor: target.ID, Amount: call.damage,
		Reaction: &reactionEvent{Kind: string(reaction.Concentration), Window: w.ID, ByMaster: true},
	}
	if waits {
		return ev, touch(ctx, c)
	}
	return s.rollAskedSave(ctx, c, call, target, w.ID, ev)
}

// askTarget finds the combatant and checks a save can be asked of it: it concentrates, and no save of it waits.
func askTarget(ctx context.Context, c *combatTx, call askCall) (playdb.Combatant, error) {
	var none playdb.Combatant
	if err := notEnded(c.enc); err != nil {
		return none, err
	}
	if c.enc.Status != statusActive { // the windows of a combat not yet begun are read by nobody
		return none, errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOT_ACTIVE, "the combat is not running")
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return none, err
	}
	target, err := findCombatant(cs, call.combatantID, viewerOf(call.m))
	if err != nil {
		return none, err
	}
	if target.ConcentrationSpell == nil {
		return none, connect.NewError(connect.CodeFailedPrecondition, errors.New("the combatant is not concentrating on a spell"))
	}
	open, err := openWindowsOf(ctx, c)
	if err != nil {
		return none, err
	}
	if slices.ContainsFunc(open, func(w playdb.ReactionWindow) bool {
		return w.Kind == string(reaction.Concentration) && w.ReactorID != nil && *w.ReactorID == target.ID
	}) {
		return none, errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_CONCENTRATION_SAVE_PENDING, "a concentration save of this combatant waits already")
	}
	return target, nil
}

// saveWaits says the save stays in its window: a player's character's is its owner's to roll, and a creature with a use of
// Legendary Resistance left is the master's, who chooses it with the answer.
func (s *Service) saveWaits(ctx context.Context, c *combatTx, target playdb.Combatant) (bool, error) {
	if target.Kind == kindPlayer {
		return true, nil
	}
	if target.Kind != kindNPC {
		return false, nil
	}
	profile, err := s.legendaryProfileOf(ctx, c, target)
	if err != nil || profile.ResistancePerDay == 0 {
		return false, err
	}
	spent, err := readCreatureSpent(ctx, c.q, target.ID)
	if err != nil {
		return false, err
	}
	return usesLeft(profile.ResistancePerDay, spent.count(spentLegendaryResistance)) > 0, nil
}

// rollAskedSave answers the window the ask just opened as the master's ResolveConcentrationSave with the app's die does, in
// the same transaction. asked is the event of an ask whose window stays open, which stands if the roll stops at a question.
func (s *Service) rollAskedSave(ctx context.Context, c *combatTx, call askCall, target playdb.Combatant, windowID string, asked actionEvent) (any, error) {
	answer := concentrationCall{
		m: call.m, key: call.key, encID: call.encID, winID: windowID, in: rollInput{inApp: true},
		msg: &playv1.ResolveConcentrationSaveRequest{
			CampaignId: call.m.CampaignID, EncounterId: call.encID, WindowId: windowID, IdempotencyKey: call.key,
			Roll: &playv1.ResolveConcentrationSaveRequest_RollInApp{RollInApp: true},
		},
	}
	var run concentrationRun
	made, err := s.writeConcentrationSave(ctx, c, answer, &run)
	if err != nil {
		return nil, err
	}
	ev, ok := made.(actionEvent)
	if !ok {
		c.released.waits = append(c.released.waits, c.changedWaits()...) // the roll stopped at a question, which holds the combat
		return asked, touch(ctx, c)
	}
	ev.Amount, c.characterID = asked.Amount, &target.CharacterID
	return ev, nil
}

// concentrationAsked is the line of a save the master asked: the line of a save once it was rolled, and while it waits a
// line the master alone reads. It is the line the master's undo finds.
func (b *logBuilder) concentrationAsked(e playdb.ListEncounterEventsRow, entry *logEntry) bool {
	entry.askedSave, entry.masterOnly = true, entry.ev.D20 == 0
	return b.reactionAnswered(e, entry)
}

// concentrationAsked: the window nobody answered closes, with nobody told why, as the windows of a damage taken back do.
// What a save rolled by the ask ended comes back with the other ended concentrations (endedConcentrationsBack).
func (u *undoer) concentrationAsked(ctx context.Context, ev actionEvent) error {
	if ev.Reaction == nil {
		return nil
	}
	why := string(reaction.ReasonTriggerGone)
	_, err := u.c.q.CloseReactionWindow(ctx, playdb.CloseReactionWindowParams{
		ID: ev.Reaction.Window, Status: windowClosed, ClosedReason: &why, AnsweredAt: &u.c.now,
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) { // no rows: the save was rolled by the ask
		return fmt.Errorf("close the window of an ask taken back: %w", err)
	}
	return nil
}

// keepAsked puts in the event of an applied damage the DC and the cast it asks, so that a retry answers them. It keeps them
// in st too: askAfterTrap takes the DC of a spell the combat holds from there.
func (s *Service) keepAsked(ctx context.Context, q *playdb.Queries, sessionID string, st *trapSettle, ev *actionEvent) error {
	if !st.apply {
		return nil
	}
	asked, err := s.concentrationAsked(ctx, q, sessionID, st.before, st.after)
	st.check, ev.ConcentrationDC, ev.CastID = asked, asked.dc, asked.castID
	return err
}
