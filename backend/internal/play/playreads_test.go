package play

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/scenariotest"
)

// The reads of the play scenarios' runner, by name. A read answers the fields it can be asked for as a map: the
// scenario names the fields it wants, and each must be equal. A read the table lacks fails its scenario.

// observed is what a read saw: its fields by name.
type observed map[string]any

type readFunc func(p *play, sel map[string]any) observed

var playReads = map[string]readFunc{
	"result":       readResult,
	"attacks_left": readAttacksLeft,
	"economy":      readEconomy,
	"conditions":   readConditions,
	"movement":     readMovement,
	"roll":         readRoll,
	"damage":       readDamage,
}

// problem is a wanted field a read did not have.
type problem struct{ read, text string }

func (p *play) observe(e scenariotest.PlayExpect) observed {
	read, ok := playReads[e.Read]
	if !ok {
		fail("the runner does not read %s", e.Read)
	}
	return read(p, e.Sel)
}

// readsBefore takes the reads that want a change, before the act; the others are nil.
func (p *play) readsBefore(expects []scenariotest.PlayExpect) []observed {
	out := make([]observed, len(expects))
	for i, e := range expects {
		if _, wants := e.Want["change"]; wants {
			out[i] = p.observe(e)
		}
	}
	return out
}

// compare takes every read and lists the wanted fields it does not have.
func (p *play) compare(expects []scenariotest.PlayExpect, before []observed) []problem {
	var out []problem
	for i, e := range expects {
		got := p.observe(e)
		if before[i] != nil {
			got["change"] = changeOf(e, before[i], got)
		}
		out = append(out, wantedFields(e, got)...)
	}
	return out
}

func changeOf(e scenariotest.PlayExpect, before, after observed) int {
	was, ok1 := before["value"].(int)
	now, ok2 := after["value"].(int)
	if !ok1 || !ok2 {
		fail("read %s has no number to take a change of", e.Read)
	}
	return now - was
}

// wantedFields lists the fields the expect wants that the read did not see so.
func wantedFields(e scenariotest.PlayExpect, got observed) []problem {
	var out []problem
	for _, field := range slices.Sorted(maps.Keys(e.Want)) {
		have, ok := got[field]
		if !ok || !sameJSONValue(have, e.Want[field]) {
			out = append(out, problem{e.Read, fmt.Sprintf("read %s %v: %s is %s, want %s", e.Read, e.Sel, field, show(have, ok), e.Want[field])})
		}
	}
	return out
}

func show(v any, ok bool) string {
	if !ok {
		return "not read"
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// sameJSON says whether the value, written as JSON, is the wanted one.
func sameJSONValue(have any, want json.RawMessage) bool {
	b, err := json.Marshal(have)
	if err != nil {
		return false
	}
	var x, y any
	if json.Unmarshal(b, &x) != nil || json.Unmarshal(want, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

func selString(sel map[string]any, key string) string {
	s, _ := sel[key].(string)
	return s
}

// combatant is a combatant of the combat as the master reads it.
func (p *play) combatant(label string) *playv1.Combatant {
	id := p.id(label)
	for _, c := range p.encounter().GetCombatants() {
		if c.GetId() == id {
			return c
		}
	}
	fail("no combatant %q in the combat", label)
	return nil
}

func readResult(p *play, _ map[string]any) observed {
	if p.actErr == nil {
		return observed{"value": "accepted"}
	}
	return observed{"value": "refused", "reason": refusalReason(p.actErr)}
}

// refusalReason is the lower-case member of the blocked reason of whichever set sent the refusal, or the code's name.
func refusalReason(err error) string {
	ce, ok := errors.AsType[*connect.Error](err)
	if !ok {
		return err.Error()
	}
	for _, d := range ce.Details() {
		if r := blockedMember(d); r != "" {
			return r
		}
	}
	return strings.ToLower(ce.Code().String())
}

func blockedMember(d *connect.ErrorDetail) string {
	msg, err := d.Value()
	if err != nil {
		return ""
	}
	m := msg.ProtoReflect()
	fd := m.Descriptor().Fields().ByName("reason")
	if !strings.HasSuffix(string(m.Descriptor().Name()), "Blocked") || fd == nil || fd.Enum() == nil {
		return ""
	}
	value := fd.Enum().Values().ByNumber(m.Get(fd).Enum())
	if value == nil {
		return ""
	}
	_, member, _ := strings.Cut(string(value.Name()), "_REASON_")
	return strings.ToLower(member)
}

func readAttacksLeft(p *play, sel map[string]any) observed {
	res := call(p, p.master.combat.GetTurnOptions, &playv1.GetTurnOptionsRequest{
		CampaignId: p.camp, EncounterId: p.encID, CombatantId: p.id(selString(sel, "who")),
	})
	return observed{"value": int(res.GetOptions().GetEconomy().GetAttacksLeft())}
}

var economyFlags = map[string]func(*playv1.Combatant) bool{
	"action":             (*playv1.Combatant).GetActionUsed,
	"bonus_action":       (*playv1.Combatant).GetBonusActionUsed,
	"reaction":           (*playv1.Combatant).GetReactionUsed,
	"object_interaction": (*playv1.Combatant).GetObjectInteractionUsed,
}

func readEconomy(p *play, sel map[string]any) observed {
	flag, ok := economyFlags[selString(sel, "which")]
	if !ok {
		fail("the runner does not read economy %q", selString(sel, "which"))
	}
	return observed{"value": flag(p.combatant(selString(sel, "who")))}
}

func readConditions(p *play, sel map[string]any) observed {
	keys := slices.Clone(p.combatant(selString(sel, "who")).GetConditions())
	slices.Sort(keys)
	if keys == nil {
		keys = []string{}
	}
	return observed{"value": keys}
}

var movementFields = map[string]func(*playv1.Combatant) int32{
	"used":  (*playv1.Combatant).GetMovementUsedDft,
	"left":  (*playv1.Combatant).GetMovementLeftDft,
	"speed": (*playv1.Combatant).GetSpeedDft,
}

func readMovement(p *play, sel map[string]any) observed {
	field, ok := movementFields[selString(sel, "which")]
	if !ok {
		fail("the runner does not read movement %q", selString(sel, "which"))
	}
	return observed{"value": int(field(p.combatant(selString(sel, "who"))))}
}

// enumWord is the member of an enum as a scenario writes it: lower case, without the enum's prefix.
func enumWord(e fmt.Stringer, prefix string) string {
	return strings.ToLower(strings.TrimPrefix(e.String(), prefix))
}

// readRoll reads the attack roll the act made, from the response of the call.
func readRoll(p *play, sel map[string]any) observed {
	if kind := selString(sel, "kind"); kind != "attack" {
		fail("the runner does not read a roll of kind %q", kind)
	}
	index, _ := sel["index"].(float64)
	if int(index) >= len(p.rolls) {
		fail("the act made %d attack rolls, none is number %d", len(p.rolls), int(index))
	}
	r := p.rolls[int(index)]
	if who := selString(sel, "who"); r.GetAttackerId() != p.id(who) {
		fail("the attack roll %d is not %s's", int(index), who)
	}
	d := r.GetD20()
	return observed{
		"faces": append([]int32{}, d.GetFaces()...), "modifier": int(d.GetModifier()), "total": int(d.GetTotal()),
		"mode": enumWord(r.GetMode(), "ROLL_MODE_"), "outcome": enumWord(r.GetOutcome(), "ATTACK_OUTCOME_"),
	}
}

// damageOf is the last damage line of the combat log against the target, as the master reads it.
func (p *play) damageOf(target string) *playv1.CombatLogDamage {
	log := call(p, p.master.combat.ListCombatLog, &playv1.ListCombatLogRequest{CampaignId: p.camp, EncounterId: p.encID})
	var found *playv1.CombatLogDamage
	for _, round := range log.GetRounds() {
		for _, e := range round.GetEntries() {
			if d := e.GetDamage(); d != nil && !d.GetHealing() && e.GetTargetLabel() == target {
				found = d
			}
		}
	}
	if found == nil {
		fail("the combat log holds no damage to %s", target)
	}
	return found
}

func readDamage(p *play, sel map[string]any) observed {
	d := p.damageOf(selString(sel, "target"))
	typ := selString(sel, "type")
	if typ == "" {
		return observed{"rolled": int(d.GetRoll().GetTotal()), "amount": int(d.GetAmount())}
	}
	if len(d.GetParts()) == 0 {
		return wholeDamageOfType(d, typ)
	}
	var held []*playv1.DamagePartRoll
	for _, part := range d.GetParts() {
		if part.GetDamageTypeKey() == typ {
			held = append(held, part)
		}
	}
	switch len(held) {
	case 0:
		return observed{"absent": true}
	case 1:
		return partOfType(held[0], d.GetSteps(), typ)
	}
	fail("%d parts of the damage hold %s: read the damage without a type", len(held), typ)
	return nil
}

// wholeDamageOfType answers a type read of a damage of one part, from its roll and its type.
func wholeDamageOfType(d *playv1.CombatLogDamage, typ string) observed {
	if d.GetDamageTypeKey() != typ {
		return observed{"absent": true}
	}
	rolled := 0
	for _, f := range d.GetRoll().GetFaces() {
		rolled += int(f)
	}
	return withStep(observed{"rolled": rolled, "flat": int(d.GetRoll().GetModifier())}, d.GetSteps(), typ)
}

func partOfType(part *playv1.DamagePartRoll, steps []*playv1.DamageStep, typ string) observed {
	return withStep(observed{"rolled": int(part.GetSum()), "flat": int(part.GetFlat())}, steps, typ)
}

// withStep adds the step the damage of the type went through, when one did.
func withStep(o observed, steps []*playv1.DamageStep, typ string) observed {
	for _, s := range steps {
		if s.GetDamageTypeKey() == typ {
			o["step"], o["before"], o["after"] = enumWord(s.GetKind(), "DAMAGE_STEP_KIND_"), int(s.GetBefore()), int(s.GetAfter())
			break
		}
	}
	return o
}
