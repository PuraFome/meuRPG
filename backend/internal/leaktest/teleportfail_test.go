package leaktest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

const teleportSpell = "spell:misty-step"

// teleportWorld is a combat on Ana's character's turn, mounted on a creature the players do not see, with another
// such creature on a square next to it: a teleport to a free square fails for the mount, one to the other square for
// the creature. The master, Ana, Caio and the table screen read each.
type teleportWorld struct {
	*world
	streams []*streamWatcher // master, Ana, Caio
}

// teleportRead is what every reader got of one failed cast.
type teleportRead struct {
	answer, again *playv1.CastSpellResponse
	second        string
	logs          [3]*playv1.ListCombatLogResponse  // master, Ana, Caio
	fights        [2]*playv1.GetEncounterResponse   // Ana, Caio
	options       [2]*playv1.GetTurnOptionsResponse // Ana, Caio
	screen        *playv1.GetTableScreenResponse
	events        [3][]string
}

func newTeleportWorld(t *testing.T) *teleportWorld {
	t.Helper()
	w := newWorld(t)
	ctx := t.Context()
	now := must(w.master.characters.GetCharacter(ctx, rq(&charactersv1.GetCharacterRequest{CampaignId: w.campaign, CharacterId: w.pens.GetId()}))).GetCharacter()
	sheet := w.fullSheet("class:wizard", "race:gnome", 3)
	sheet.GetFull().KnownSpellKeys, sheet.GetFull().PreparedSpellKeys = []string{teleportSpell}, []string{teleportSpell}
	must(w.master.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: w.campaign, CharacterId: now.GetId(), Revision: now.GetRevision(), Name: now.GetName(), Sheet: sheet,
	})))
	w.toTurnOf(w.pens.GetId())
	e := w.encounter.GetId()
	rider, mount, other := w.combatant(w.pens), w.combatant(w.hiddenNPC), w.combatant(w.seenNPC)
	must(w.master.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: e, CombatantId: other.GetId(), IdempotencyKey: newKey(), Hidden: true})))
	w.placeForced(w.master, e, placement{rider.GetId(), 9, 8}, placement{mount.GetId(), 9, 8}, placement{other.GetId(), 9, 7})
	must(w.master.combat.SetCombatantMount(ctx, rq(&playv1.SetCombatantMountRequest{CampaignId: w.campaign, EncounterId: e, CombatantId: mount.GetId(), IdempotencyKey: newKey(), Kind: "controlled"})))
	if _, err := w.pool.Exec(ctx, `UPDATE combatants SET mounted_on_id = $1 WHERE id = $2`, mount.GetId(), rider.GetId()); err != nil {
		t.Fatalf("put the rider on the mount: %v", err)
	}
	w.chooseScreen(t, must(w.master.screen.GetTableScreen(ctx, rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign}))).GetChoiceRevision(), false, playv1.TableScreenKind_TABLE_SCREEN_KIND_COMBAT)
	tw := &teleportWorld{world: w}
	for _, p := range []*person{w.master, w.ana, w.caio} {
		tw.streams = append(tw.streams, w.watchStream(p))
	}
	return tw
}

// cast casts the teleport to the square as Ana, reads everything and takes the cast back.
func (tw *teleportWorld) cast(t *testing.T, col, row int32) teleportRead {
	t.Helper()
	ctx := t.Context()
	e := tw.encounter.GetId()
	req := &playv1.CastSpellRequest{
		CampaignId: tw.campaign, EncounterId: e, CasterId: tw.combatant(tw.pens).GetId(), SpellKey: teleportSpell,
		Slot: &playv1.SpellSlot{Level: 2}, Destination: &playv1.SpellOrigin{Col: col, Row: row}, IdempotencyKey: newKey(),
	}
	tw.settle(tw.streams...)
	var from [3]int
	for i, sw := range tw.streams {
		from[i] = sw.count()
	}
	var out teleportRead
	out.answer = must(tw.ana.combat.CastSpell(ctx, rq(req)))
	tw.settle(tw.streams...)
	for i, sw := range tw.streams {
		for _, ev := range sw.since(from[i]) {
			if c := eventCase(ev); c != "heartbeat" {
				out.events[i] = append(out.events[i], c)
			}
		}
	}
	out.again = must(tw.ana.combat.CastSpell(ctx, rq(req)))
	next := proto.CloneOf(req)
	next.IdempotencyKey = newKey()
	_, err := tw.ana.combat.CastSpell(ctx, rq(next))
	out.second = fmt.Sprint(err)
	for i, p := range []*person{tw.master, tw.ana, tw.caio} {
		out.logs[i] = must(p.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: tw.campaign, EncounterId: e})))
	}
	own := []*charactersv1.Character{tw.pens, tw.toren}
	for i, p := range []*person{tw.ana, tw.caio} {
		out.fights[i] = must(p.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: tw.campaign})))
		out.options[i] = must(p.combat.GetTurnOptions(ctx, rq(&playv1.GetTurnOptionsRequest{CampaignId: tw.campaign, EncounterId: e, CombatantId: tw.combatant(own[i]).GetId()})))
	}
	out.screen = must(tw.master.screen.GetTableScreen(ctx, rq(&playv1.GetTableScreenRequest{CampaignId: tw.campaign})))
	must(tw.master.combat.UndoLastAction(ctx, rq(&playv1.UndoLastActionRequest{
		CampaignId: tw.campaign, EncounterId: e, IdempotencyKey: newKey(), ExpectedEventId: out.logs[0].GetUndoableEventId(),
	})))
	return out
}

// perWrite are the fields that number or date a write, not what it says: two casts in one world differ in them.
var perWrite = []protoreflect.Name{"cast_id", "revision", "seq", "last_seq", "undoable_event_id", "updated_at", "at"}

// unnumbered is m without the fields of perWrite and without the ids of the log's entries.
func unnumbered[M proto.Message](m M) M {
	out := proto.CloneOf(m)
	clearPerWrite(out.ProtoReflect())
	return out
}

func clearPerWrite(msg protoreflect.Message) {
	msg.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if slices.Contains(perWrite, fd.Name()) || (fd.Name() == "id" && msg.Descriptor().Name() == "CombatLogEntry") {
			msg.Clear(fd)
		} else if fd.Kind() == protoreflect.MessageKind && !fd.IsMap() {
			clearIn(fd, v)
		}
		return true
	})
}

func clearIn(fd protoreflect.FieldDescriptor, v protoreflect.Value) {
	if !fd.IsList() {
		clearPerWrite(v.Message())
		return
	}
	for i := range v.List().Len() {
		clearPerWrite(v.List().Get(i).Message())
	}
}

func sameMessage[M proto.Message](t *testing.T, what string, a, b M) {
	t.Helper()
	if x, y := unnumbered(a), unnumbered(b); !proto.Equal(x, y) {
		t.Errorf("%s differs between the two causes:\n%s\n%s", what, jsonOf(x), jsonOf(y))
	}
}

// A teleport that fails reads the same whatever keeps the caster off the square, for every reader but the master.
func TestRN10_AFailedTeleportReadsTheSameForEveryCause(t *testing.T) {
	t.Parallel()
	tw := newTeleportWorld(t)
	mount, creature := tw.cast(t, 10, 8), tw.cast(t, 9, 7)

	if !mount.answer.GetCast().GetFailed() || mount.answer.GetCast().GetFailedWhyPt() != "" {
		t.Fatalf("Ana's answer = %v, want a failed cast with no cause", mount.answer.GetCast())
	}
	sameMessage(t, "the answer", mount.answer, creature.answer)
	sameMessage(t, "the retried answer", mount.again, creature.again)
	sameMessage(t, "the retry", mount.answer.GetCast(), mount.again.GetCast())
	sameMessage(t, "Ana's log", mount.logs[1], creature.logs[1])
	sameMessage(t, "Caio's log", mount.logs[2], creature.logs[2])
	sameMessage(t, "the table screen", mount.screen, creature.screen)
	if mount.second != creature.second {
		t.Errorf("a second cast is refused differently: %q / %q", mount.second, creature.second)
	}
	if !strings.Contains(jsonOf(mount.screen), "a magia falhou") {
		t.Errorf("the table screen does not say that the spell failed: %s", jsonOf(mount.screen))
	}
	for i, name := range []string{"Ana", "Caio"} {
		sameMessage(t, name+"'s combat", mount.fights[i], creature.fights[i])
		sameMessage(t, name+"'s turn options", mount.options[i], creature.options[i])
		if !slices.Equal(mount.events[i+1], creature.events[i+1]) {
			t.Errorf("%s hears %v for one cause and %v for the other", name, mount.events[i+1], creature.events[i+1])
		}
	}
	tw.checkCauses(t, mount, creature)
}

// checkCauses is the positive control: the master reads each cause and no other reader reads either.
func (tw *teleportWorld) checkCauses(t *testing.T, mount, creature teleportRead) {
	t.Helper()
	const mountWhy, creatureWhy = "A montaria não pode ir junto.", "Havia uma criatura no espaço escolhido."
	for why, got := range map[string]teleportRead{mountWhy: mount, creatureWhy: creature} {
		if master := jsonOf(got.logs[0]); !strings.Contains(master, why) {
			t.Errorf("the master's log does not read %q", why)
		}
		others := jsonOf(got.answer) + jsonOf(got.again) + jsonOf(got.logs[1]) + jsonOf(got.logs[2]) + jsonOf(got.screen)
		if strings.Contains(others, why) || strings.Contains(others, "failedWhy") {
			t.Errorf("a reader that is not the master reads the cause %q", why)
		}
	}
}
