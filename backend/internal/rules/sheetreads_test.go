package rules

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/PuraFome/meuRPG/backend/internal/platform/scenariotest"
)

// shEntry is one value of the sheet that a scenario can read: the read it belongs to, its key within the
// read and the value. Sub (melee or ranged, for a weapon line) and Tags (a choice's sources, kind and picks)
// are what an expect selects by besides the key.
type shEntry struct {
	Read, Key, Sub string
	Val            any
	Tags           []string
}

// shSnap holds every entry of one side, by "<read>/<key>".
type shSnap map[string]shEntry

func (s shSnap) add(read, key string, val any) {
	s[read+"/"+key] = shEntry{Read: read, Key: key, Val: val}
}

func (s shSnap) addSub(read, key, sub string, val any) {
	s[read+"/"+key] = shEntry{Read: read, Key: key, Sub: sub, Val: val}
}

// addUnion keeps, under one id, the sorted union of every list given for it: two entries of one id do not
// overwrite each other.
func (s shSnap) addUnion(read, key string, vals []string) {
	all := slices.Clone(vals)
	if old, ok := s[read+"/"+key]; ok && old.Val != "" {
		all = append(all, strings.Split(old.Val.(string), ",")...)
	}
	sort.Strings(all)
	s.add(read, key, strings.Join(slices.Compact(all), ","))
}

const shUnlimitedResource = 99

var shSpeedKinds = []string{"walk", "fly", "swim", "climb", "burrow"}

// shSnapshot reads the whole sheet of a Build.
func shSnapshot(c *Content, b Build, d Derived, levelUpTo string) shSnap {
	s := shSnap{}
	s.add("armor_class", "", d.ArmorClass)
	s.add("initiative", "", d.Initiative)
	s.add("hit_points_max", "", d.HitPointsMax)
	s.add("hover", "", d.Hover)
	shAbilities(s, d)
	shSpeeds(s, d)
	shSenses(s, d)
	shWeapons(s, d)
	shCounts(s, d)
	shSpells(s, d)
	shLists(s, c, d)
	shHints(s, d)
	shChoices(s, c, b)
	shLevelUp(s, c, b, levelUpTo)
	return s
}

func shAbilities(s shSnap, d Derived) {
	for _, a := range d.Abilities {
		s.add("ability_score", string(a.Ability), a.Score)
	}
	for _, st := range d.SavingThrows {
		s.add("saving_throw", string(st.Ability), st.Bonus)
	}
	for _, sk := range d.Skills {
		s.add("skill", sk.Key, sk.Bonus)
	}
	s.add("passive", "perception", d.PassivePerception)
	s.add("passive", "investigation", d.PassiveInvestigation)
	s.add("passive", "insight", d.PassiveInsight)
	for _, sc := range d.Spellcasting {
		s.add("spellcasting_attack_bonus", sc.Class, sc.AttackBonus)
		s.add("spellcasting_save_dc", sc.Class, sc.SaveDC)
	}
}

func shSpeeds(s shSnap, d Derived) {
	for i, v := range []int{d.SpeedWalkFt, d.SpeedFlyFt, d.SpeedSwimFt, d.SpeedClimbFt, d.SpeedBurrowFt} {
		s.add("speed", shSpeedKinds[i], v)
	}
}

// shSenses keeps the largest range among the sources of a sense.
func shSenses(s shSnap, d Derived) {
	for _, se := range d.Senses {
		if old, ok := s["sense/"+se.Key]; !ok || se.RangeFt > old.Val.(int) {
			s.add("sense", se.Key, se.RangeFt)
		}
	}
}

// shDiceText writes dice as "<count>d<sides>", empty when there are no dice.
func shDiceText(f DiceFormula) string {
	if f.Count == 0 {
		return ""
	}
	return fmt.Sprintf("%dd%d", f.Count, f.Sides)
}

func shWeapons(s shSnap, d Derived) {
	for _, a := range d.Attacks {
		if a.Kind != "weapon" {
			continue
		}
		sub := "ranged"
		if a.Melee {
			sub = "melee"
		}
		s.addSub("weapon_attack", a.Key, sub, a.AttackBonus)
		s.addSub("weapon_damage", a.Key, sub, a.DamageDice.Bonus)
		s.add("weapon_dice", a.Key, shDiceText(a.DamageDice))
		s.add("weapon_versatile", a.Key, shDiceText(a.VersatileDice))
		s.add("weapon_type", a.Key, a.DamageType)
		s.add("ammunition", a.Key, a.AmmunitionKey)
	}
}

func shCounts(s shSnap, d Derived) {
	for _, r := range d.Resources {
		var v any = r.Max
		if r.Max == shUnlimitedResource {
			v = "unlimited"
		}
		s.add("count_total", "resource:"+r.Key, v)
	}
	for _, h := range d.HitDice {
		s.add("count_total", "hit_dice:d"+strconv.Itoa(h.Die), h.Count)
	}
	for i, n := range d.SpellSlots {
		s.add("count_total", "spell_slots:"+strconv.Itoa(i+1), n)
	}
	if d.PactMagic != nil {
		s.add("count_total", "pact_slots", d.PactMagic.Slots)
		s.add("count_total", "pact_slot_level", d.PactMagic.SlotLevel)
	}
}

func shSpells(s shSnap, d Derived) {
	for _, sp := range d.Spells {
		s.add("spell", sp.Spell.Key, sp.Prepared)
	}
	for _, g := range d.GrantedSpells {
		s.add("granted_spell", g.Spell.Key+"|"+g.Source, true)
	}
	for _, l := range d.Languages {
		s.add("language", l.Key, true)
	}
	for _, i := range d.Issues {
		s.add("issue", i.Code, true)
	}
}

func shLists(s shSnap, c *Content, d Derived) {
	shImmunities(s, c.Resistances(d), c.ConditionImmunities(d))
	for _, dr := range d.DamageReductions {
		s.add("damage_reduction", dr.Source+"|"+strconv.FormatBool(dr.Nonmagical), dr.Amount)
	}
	for _, f := range d.Flags {
		s.add("flag", f, true)
	}
}

// shImmunities puts the resistances and condition immunities in the snapshot; entries of one id merge into
// the union of their values.
func shImmunities(s shSnap, resistances []Resistance, immunities []ConditionImmunity) {
	for _, r := range resistances {
		s.addUnion("resistance", shResistanceKey(r), r.DamageTypes)
	}
	for _, ci := range immunities {
		s.addUnion("condition_immunity", ci.Source, ci.Conditions)
	}
}

// shResistanceKey tells two resistances of one source apart by their kind, their limit to nonmagical attacks
// and the state they hold in.
func shResistanceKey(r Resistance) string {
	return strings.Join([]string{r.Source, r.Kind, strconv.FormatBool(r.Nonmagical), r.While}, "|")
}

// shHints keys a hint by mode, source and target, and a bonus also by its value (a note counts by source and
// target, not by its wording).
func shHints(s shSnap, d Derived) {
	for _, h := range d.Hints {
		key := h.Mode + "|" + h.Source + "|" + h.Target
		if h.Mode == "bonus" {
			key += "|" + strconv.Itoa(h.Value)
		}
		s.add("hint", key, true)
	}
}

var shChoiceKinds = map[ChoiceKind]string{
	ChoiceKindOptions: "options", ChoiceKindAbilities: "abilities", ChoiceKindEnemy: "enemy",
	ChoiceKindLanguage: "language", ChoiceKindSpells: "spells",
}

func shChoices(s shSnap, c *Content, b Build) {
	for _, g := range c.Choices(b).Groups {
		for _, ch := range g.Choices {
			if _, dup := s["choice_offered/"+ch.Key]; dup {
				continue
			}
			kind := shChoiceKinds[ch.Kind]
			e := shEntry{Read: "choice_offered", Key: ch.Key, Val: fmt.Sprintf("%s x%d", kind, ch.Picks)}
			e.Tags = []string{"source=" + ch.FeatureKey, "source=" + g.SourceKey, "kind=" + kind, "picks=" + strconv.Itoa(ch.Picks)}
			s["choice_offered/"+ch.Key] = e
		}
	}
}

func shLevelUp(s shSnap, c *Content, b Build, class string) {
	if class == "" {
		return
	}
	offer, err := LevelUpOptions(b, class, c)
	if err != nil {
		s.add("level_up", "error", err.Error())
		return
	}
	s.add("level_up", "subclass_due", offer.SubclassDue)
	s.add("level_up", "ability_score_improvement", offer.AbilityScoreImprovement)
}

// shShow is the value of an id as text; an entry that is missing or an empty string reads "absent".
func shShow(s shSnap, id string) string {
	if e, ok := s[id]; ok && e.Val != "" {
		return fmt.Sprintf("%v", e.Val)
	}
	return "absent"
}

// shDifferent lists the ids whose value differs between the sides, an empty string counting as absent.
func shDifferent(a, b shSnap) []string {
	set := map[string]bool{}
	for _, s := range []shSnap{a, b} {
		for id := range s {
			if shShow(a, id) != shShow(b, id) {
				set[id] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func shUncovered(id string, with, without shSnap) string {
	return fmt.Sprintf("read %s: no expect covers it; case %s, contrast %s", id, shShow(with, id), shShow(without, id))
}

// shSelectors are the selectors each read takes; any other one set on an entry is an error.
var shSelectors = map[string][]string{
	"armor_class": {}, "initiative": {}, "hit_points_max": {}, "hover": {},
	"saving_throw": {"ability"}, "skill": {"key"}, "passive": {"which"}, "speed": {"kind"}, "sense": {"key"},
	"weapon_attack": {"which"}, "weapon_damage": {"which"}, "weapon": {"key", "which"}, "ammunition": {"key"},
	"damage_reduction": {"source"}, "resistance": {"source"}, "condition_immunity": {"source"},
	"hint": {"source", "target", "mode"}, "flag": {"key"}, "ability_score": {"ability"},
	"spellcasting": {"class", "which"}, "count_total": {"count"}, "spell": {"key", "prepared"},
	"granted_spell": {"key", "source"}, "language": {"key"}, "choice_offered": {"source", "kind", "picks"},
	"level_up": {"which"}, "issue": {"code"},
}

func shSet(e scenariotest.Expect) map[string]bool {
	return map[string]bool{
		"ability": e.Ability != "", "key": e.Key != "", "which": e.Which != "", "kind": e.Kind != "",
		"mode": e.Mode != "", "target": e.Target != "", "source": e.Source != "", "count": e.Count != "",
		"code": e.Code != "", "class": e.Class != "", "picks": e.Picks != 0, "prepared": e.Prepared,
		"range_ft": e.RangeFt != 0,
	}
}

var shAbilityNames = []string{"str", "dex", "con", "int", "wis", "cha", "all"}

// shClosed are the values each closed selector may take; an empty value is allowed only where it is listed.
var shClosed = map[string]map[string][]string{
	"weapon":         {"which": {"attack_bonus", "damage_dice", "damage_flat", "versatile_dice", "damage_type"}},
	"passive":        {"which": {"perception", "investigation", "insight"}},
	"level_up":       {"which": {"subclass_due", "ability_score_improvement"}},
	"spellcasting":   {"which": {"", "attack_bonus", "save_dc"}},
	"weapon_attack":  {"which": {"melee", "ranged"}},
	"weapon_damage":  {"which": {"melee", "ranged"}},
	"speed":          {"kind": shSpeedKinds},
	"choice_offered": {"kind": {"options", "abilities", "enemy", "language", "spells"}},
	"saving_throw":   {"ability": shAbilityNames},
	"ability_score":  {"ability": shAbilityNames},
	"hint":           {"mode": {"", "advantage", "disadvantage", "bonus", "note"}},
}

var shCountShape = regexp.MustCompile(`^(resource:.+|hit_dice:d[0-9]+|spell_slots:[1-9]|pact_slots|pact_slot_level)$`)

// shClosedProblem returns what is wrong with a closed selector of the entry, or "".
func shClosedProblem(e scenariotest.Expect) string {
	values := map[string]string{"which": e.Which, "kind": e.Kind, "ability": e.Ability, "mode": e.Mode}
	for name, allowed := range shClosed[e.Read] {
		if !slices.Contains(allowed, values[name]) {
			return fmt.Sprintf("read %s: %s %q is none of %s", e.Read, name, values[name], strings.Join(allowed, ", "))
		}
	}
	if e.Read == "count_total" && !shCountShape.MatchString(e.Count) {
		return fmt.Sprintf("read count_total: count %q is not resource:<key>, hit_dice:d<N>, spell_slots:<1-9>, pact_slots or pact_slot_level", e.Count)
	}
	return ""
}

// shValidate refuses a read the runner does not know, a selector the read does not take and a closed
// selector set outside its values.
func shValidate(list []scenariotest.Expect) error {
	for _, e := range list {
		allowed, ok := shSelectors[e.Read]
		if !ok {
			return fmt.Errorf("unknown read %q: the spec has no such read", e.Read)
		}
		if msg := shClosedProblem(e); msg != "" {
			return errors.New(msg)
		}
		if e.Read == "choice_offered" && e.Picks == 0 {
			return errors.New("read choice_offered: the entry must say its picks")
		}
		for name, set := range shSet(e) {
			if set && !slices.Contains(allowed, name) {
				return fmt.Errorf("read %s: selector %s is not one the spec gives it", e.Read, name)
			}
		}
	}
	return nil
}

// shWeaponReads maps the which of a weapon read to the snapshot read that holds it.
var shWeaponReads = map[string]string{
	"attack_bonus": "weapon_attack", "damage_flat": "weapon_damage", "damage_dice": "weapon_dice",
	"versatile_dice": "weapon_versatile", "damage_type": "weapon_type",
}

// shMatches says whether an entry is one the expect reads.
func shMatches(e scenariotest.Expect, en shEntry) bool {
	switch e.Read {
	case "saving_throw", "ability_score":
		return en.Read == e.Read && (e.Ability == "all" || en.Key == e.Ability)
	case "skill":
		return en.Read == e.Read && (e.Key == "all" || en.Key == e.Key)
	case "passive", "level_up":
		return en.Read == e.Read && en.Key == e.Which
	case "speed":
		return en.Read == e.Read && en.Key == e.Kind
	case "weapon_attack", "weapon_damage":
		return en.Read == e.Read && en.Sub == e.Which
	case "weapon":
		return en.Read == shWeaponReads[e.Which] && en.Key == e.Key
	case "count_total":
		return en.Read == e.Read && en.Key == e.Count
	case "issue":
		return en.Read == e.Read && en.Key == e.Code
	case "spellcasting":
		return shMatchesSpellcasting(e, en)
	default:
		return shMatchesKeyed(e, en)
	}
}

func shMatchesSpellcasting(e scenariotest.Expect, en shEntry) bool {
	if e.Which != "" {
		return en.Read == "spellcasting_"+e.Which && en.Key == e.Class
	}
	return strings.HasPrefix(en.Read, "spellcasting_") && en.Key == e.Class
}

// shMatchesKeyed covers the reads selected by a key, a source, or both.
func shMatchesKeyed(e scenariotest.Expect, en shEntry) bool {
	if en.Read != e.Read {
		return false
	}
	switch e.Read {
	case "hint":
		return shHintMatches(e, en)
	case "choice_offered":
		return slices.Contains(en.Tags, "source="+e.Source) && slices.Contains(en.Tags, "kind="+e.Kind) &&
			slices.Contains(en.Tags, "picks="+strconv.Itoa(e.Picks))
	case "granted_spell":
		spell, source, _ := strings.Cut(en.Key, "|")
		return spell == e.Key && (e.Source == "" || source == e.Source)
	case "resistance", "condition_immunity", "damage_reduction":
		return strings.SplitN(en.Key, "|", 2)[0] == e.Source
	}
	return en.Key == e.Key
}

func shHintMatches(e scenariotest.Expect, en shEntry) bool {
	parts := strings.SplitN(en.Key, "|", 4)
	return (e.Mode == "" || parts[0] == e.Mode) && (e.Source == "" || parts[1] == e.Source) &&
		parts[2] == e.Target
}

// shIDs lists the ids of both sides that the expect reads.
func shIDs(e scenariotest.Expect, a, b shSnap) []string {
	set := map[string]bool{}
	for _, s := range []shSnap{a, b} {
		for id, en := range s {
			if shMatches(e, en) {
				set[id] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// shPresent says whether a read is on the sheet: an entry that is there and not an empty string; a level-up
// bool counts when true.
func shPresent(s shSnap, id string) bool {
	e, ok := s[id]
	if !ok {
		return false
	}
	if e.Read == "level_up" {
		return e.Val == true
	}
	return e.Val != ""
}

// shCheck checks one expect against both sides: the problems found and the ids it covers.
func shCheck(e scenariotest.Expect, with, without shSnap) (problems, covered []string) {
	ids := shIDs(e, with, without)
	if len(ids) == 0 {
		if e.ModeName() == "value" && shWantsEmpty(e) && !shNeedsLine(e) {
			return nil, nil
		}
		return []string{fmt.Sprintf("expect %s %s: no such read on either side", e.Read, shSelectorText(e))}, nil
	}
	for _, id := range ids {
		if msg := shCheckID(e, id, with, without); msg != "" {
			problems = append(problems, fmt.Sprintf("expect %s %s (%s) at %s: %s", e.Read, shSelectorText(e), e.ModeName(), id, msg))
		}
	}
	return problems, ids
}

// shNeedsLine says whether the expect names a line of the sheet (a weapon line, an ammunition line, a skill, a level-up)
// that must exist on one side: an empty value does not excuse a line that is on neither.
func shNeedsLine(e scenariotest.Expect) bool {
	return e.Read == "weapon" || e.Read == "ammunition" || e.Read == "level_up" || e.Read == "skill" && e.Key != "all"
}

func shWantsEmpty(e scenariotest.Expect) bool {
	var v any
	return json.Unmarshal(e.Value, &v) == nil && v == ""
}

func shSelectorText(e scenariotest.Expect) string {
	var parts []string
	for _, p := range []string{e.Ability, e.Key, e.Which, e.Kind, e.Mode, e.Target, e.Source, e.Count, e.Code, e.Class} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " ")
}

// shCheckID checks one entry in the expect's mode and returns the problem, or "".
func shCheckID(e scenariotest.Expect, id string, with, without shSnap) string {
	switch e.ModeName() {
	case "gained":
		return shGained(e, id, with, without, false)
	case "lost":
		return shGained(e, id, with, without, true)
	case "delta":
		return shDelta(*e.Delta, id, with, without)
	}
	return shValue(e, id, with, without)
}

// shGained wants the id present in the case and absent in the contrast (the reverse when lost); a spell's
// prepared flag is checked where it is present.
func shGained(e scenariotest.Expect, id string, with, without shSnap, lost bool) string {
	has, not, word := with, without, "gained"
	if lost {
		has, not, word = without, with, "lost"
	}
	if !shPresent(has, id) || shPresent(not, id) {
		return fmt.Sprintf("want %s; case %s, contrast %s", word, shShow(with, id), shShow(without, id))
	}
	if e.Prepared && has[id].Val != true {
		return "the spell is there but not prepared"
	}
	return ""
}

func shNumber(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func shDelta(want float64, id string, with, without shSnap) string {
	a, aok := shNumber(with[id].Val)
	b, bok := shNumber(without[id].Val)
	if !aok || !bok {
		return fmt.Sprintf("want delta %v of numbers on both sides; case %s, contrast %s", want, shShow(with, id), shShow(without, id))
	}
	if got := a - b; math.Abs(got-want) > 1e-9 {
		return fmt.Sprintf("delta %v, want %v (case %v, contrast %v)", got, want, a, b)
	}
	return ""
}

// shSame compares a value of the sheet with one of the JSON by type: a number with a number, a string with a
// string, a bool with a bool.
func shSame(have, want any) bool {
	switch w := want.(type) {
	case float64:
		n, ok := shNumber(have)
		return ok && math.Abs(n-w) < 1e-9
	case string:
		h, ok := have.(string)
		return ok && h == w
	case bool:
		h, ok := have.(bool)
		return ok && h == w
	}
	return false
}

// shValue checks the case's own value; an empty string is also an absent entry.
func shValue(e scenariotest.Expect, id string, with, without shSnap) string {
	var want any
	if err := json.Unmarshal(e.Value, &want); err != nil {
		return "value: " + err.Error()
	}
	en, ok := with[id]
	if !ok {
		if want == "" {
			return ""
		}
		return fmt.Sprintf("want value %v; absent in the case (contrast %s)", want, shShow(without, id))
	}
	if !shSame(en.Val, want) {
		return fmt.Sprintf("want value %v; case %v (contrast %s)", want, en.Val, shShow(without, id))
	}
	return ""
}
