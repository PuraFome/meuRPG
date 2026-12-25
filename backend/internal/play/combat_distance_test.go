package play

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// How far the target is in a combat without a map (RN-25): the distances the
// lists offer, what each one gives, the refusals, the marks of who stands beside
// whom and the roads an attack roll takes. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

const (
	glaiveKey = "equipment:glaive"

	farBeside  = playv1.AttackDistance_ATTACK_DISTANCE_BESIDE
	farInReach = playv1.AttackDistance_ATTACK_DISTANCE_IN_REACH
	farLong    = playv1.AttackDistance_ATTACK_DISTANCE_LONG
	farBeyond  = playv1.AttackDistance_ATTACK_DISTANCE_BEYOND
	farUnsaid  = playv1.AttackDistance_ATTACK_DISTANCE_UNSPECIFIED

	sourceLong = playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_LONG_RANGE
)

// newDistanceParty has one attack of each shape: Toren with a melee weapon, a
// reach weapon, a thrown one and a bow; Pensantus with a ranged and a touch
// attack cantrip and a spell of rays; Brisa with a save cantrip, a touch spell
// and a ranged spell attack.
func newDistanceParty(t *testing.T) *armed {
	t.Helper()
	return newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5,
			&rulesv1.AbilityScores{Strength: 16, Dexterity: 14, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8},
			[]string{battleaxe, daggerKey, longbowKey, glaiveKey}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8},
			nil, []string{fireBolt, shockingGrasp}, []string{scorchingRay, magicMissileSpell}, []string{scorchingRay, magicMissileSpell})
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 16, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8},
			[]string{maceKey}, []string{sacredFlame}, nil, []string{inflictWounds, guidingBolt})
	})
}

// distanceFight is theatreThree on the party above: Toren first, then Pensantus,
// the Goblin and Brisa.
func distanceFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newDistanceParty(t)
	e := a.theatreThree(t)
	return a, e
}

// who is the user a row of a table acts as: the master, or the player of the label.
func (a *armed) who(master bool, label string) *user {
	switch {
	case master:
		return a.master
	case label == "Pensantus":
		return a.ana
	case label == "Brisa":
		return a.bia
	}
	return a.caio
}

// far is the roll with the distance said.
func far(d playv1.AttackDistance, roll func(*playv1.RollAttackRequest)) func(*playv1.RollAttackRequest) {
	return func(r *playv1.RollAttackRequest) {
		roll(r)
		r.Distance = d
	}
}

// opt writes one choice as "BESIDE 0-5".
func opt(d playv1.AttackDistance, from, to int32) string {
	return fmt.Sprintf("%s %d-%d", distanceName(d), from, to)
}

func distanceName(d playv1.AttackDistance) string {
	return strings.TrimPrefix(d.String(), "ATTACK_DISTANCE_")
}

func optionsText(list []*playv1.AttackDistanceOption) []string {
	out := []string{}
	for _, o := range list {
		out = append(out, opt(o.GetDistance(), o.GetFromFt(), o.GetToFt()))
	}
	return out
}

func distancesOf(list []*playv1.TargetAtDistance) []string {
	out := []string{}
	for _, at := range list {
		out = append(out, distanceName(at.GetDistance()))
	}
	return out
}

// optionNames are the distances of choices written by opt.
func optionNames(choices []string) []string {
	out := []string{}
	for _, c := range choices {
		name, _, _ := strings.Cut(c, " ")
		out = append(out, name)
	}
	return out
}

func distanceList(o *playv1.GetTurnOptionsResponse, key string) *playv1.AttackTargets {
	for _, at := range o.GetAttackTargets() {
		if at.GetAttackKey() == key {
			return at
		}
	}
	return nil
}

// atDistance is the entry of a target for one distance, nil when there is none.
func atDistance(tg *playv1.TargetInReach, d playv1.AttackDistance) *playv1.TargetAtDistance {
	for _, at := range tg.GetAtDistance() {
		if at.GetDistance() == d {
			return at
		}
	}
	return nil
}

// wantKinds checks a mode, its sources in any order and the critical on a hit.
func wantKinds(t *testing.T, what string, mode playv1.RollMode, m modeRead, want playv1.RollMode, critical bool, kinds ...playv1.AdvantageSourceKind) {
	t.Helper()
	got := []playv1.AdvantageSourceKind{}
	for _, s := range m.GetSources() {
		got = append(got, s.GetKind())
	}
	wanted := append([]playv1.AdvantageSourceKind{}, kinds...)
	slices.Sort(got)
	slices.Sort(wanted)
	if mode != want || !slices.Equal(got, wanted) || m.GetCriticalOnHit() != critical {
		t.Errorf("%s: mode %v, sources %v, critical %v; want %v, %v, %v", what, mode, got, m.GetCriticalOnHit(), want, wanted, critical)
	}
}

// wantAt checks the entry of the target for one distance.
func wantAt(t *testing.T, tg *playv1.TargetInReach, d playv1.AttackDistance, want playv1.RollMode, critical bool, kinds ...playv1.AdvantageSourceKind) {
	t.Helper()
	at := atDistance(tg, d)
	if at == nil {
		t.Errorf("at_distance has no entry for %s: %v", distanceName(d), distancesOf(tg.GetAtDistance()))
		return
	}
	wantKinds(t, "at_distance "+distanceName(d), at.GetRollMode(), at, want, critical, kinds...)
}

type distanceChoices struct {
	name, attacker, key string
	master, player      []string
}

func choiceRows() []distanceChoices {
	thrown := []string{opt(farBeside, 0, 5), opt(farInReach, 0, 20), opt(farLong, 20, 60), opt(farBeyond, 60, 0)}
	return []distanceChoices{
		{name: "a melee weapon of 5 ft", attacker: "Toren", key: battleaxe},
		{
			name: "a reach weapon", attacker: "Toren", key: glaiveKey,
			master: []string{opt(farBeside, 0, 5), opt(farInReach, 0, 10), opt(farBeyond, 10, 0)},
			player: []string{opt(farInReach, 0, 10), opt(farBeyond, 10, 0)},
		},
		{name: "a thrown weapon", attacker: "Toren", key: daggerKey, master: thrown, player: thrown},
		{
			name: "a bow", attacker: "Toren", key: longbowKey,
			master: []string{opt(farBeside, 0, 5), opt(farInReach, 0, 150), opt(farLong, 150, 600), opt(farBeyond, 600, 0)},
			player: []string{opt(farInReach, 0, 150), opt(farLong, 150, 600), opt(farBeyond, 600, 0)},
		},
		{
			name: "a ranged attack cantrip", attacker: "Pensantus", key: fireBolt,
			master: []string{opt(farBeside, 0, 5), opt(farInReach, 0, 120), opt(farBeyond, 120, 0)},
			player: []string{opt(farInReach, 0, 120), opt(farBeyond, 120, 0)},
		},
		{name: "a touch cantrip", attacker: "Pensantus", key: shockingGrasp},
	}
}

func TestDistance_TheChoicesListed(t *testing.T) {
	t.Parallel()
	for _, tc := range choiceRows() {
		for role, master := range map[string]bool{"the master": true, "the player": false} {
			want := tc.player
			if master {
				want = tc.master
			}
			t.Run(tc.name+", "+role, func(t *testing.T) {
				t.Parallel()
				choicesListed(t, tc, master, want)
			})
		}
	}
}

// choicesListed checks the distances one reader is listed for the attack, and the Goblin's entries.
func choicesListed(t *testing.T, tc distanceChoices, master bool, want []string) {
	t.Helper()
	a, e := distanceFight(t)
	a.passTo(t, e, tc.attacker)
	opts := a.mustOptions(t, a.who(master, tc.attacker), e, tc.attacker)
	list := distanceList(opts, tc.key)
	if list == nil {
		t.Fatalf("no targets listed for %s", tc.key)
	}
	if got := optionsText(list.GetDistances()); !slices.Equal(got, append([]string{}, want...)) {
		t.Errorf("distances = %v, want %v", got, want)
	}
	if got := distancesOf(targetOf(opts, tc.key, "Goblin").GetAtDistance()); !slices.Equal(got, optionNames(want)) {
		t.Errorf("at_distance of the Goblin = %v, want %v", got, optionNames(want))
	}
}

// A player's target beside them is rolled from beside whatever is said, so it has
// that one entry; the master keeps every choice.
func TestDistance_TheEntriesOfATargetBeside(t *testing.T) {
	t.Parallel()
	for _, tc := range choiceRows() {
		if tc.player == nil {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, e := distanceFight(t)
			a.passTo(t, e, tc.attacker)
			a.mustBeside(t, e, "Goblin", tc.attacker)
			player := targetOf(a.mustOptions(t, a.who(false, tc.attacker), e, tc.attacker), tc.key, "Goblin")
			if got := distancesOf(player.GetAtDistance()); !slices.Equal(got, []string{"BESIDE"}) {
				t.Errorf("the player's at_distance = %v, want BESIDE alone", got)
			}
			master := targetOf(a.mustOptions(t, a.master, e, tc.attacker), tc.key, "Goblin")
			if got := distancesOf(master.GetAtDistance()); !slices.Equal(got, optionNames(tc.master)) {
				t.Errorf("the master's at_distance = %v, want %v", got, optionNames(tc.master))
			}
		})
	}
}

func TestDistance_TheSpellsThatListDistances(t *testing.T) {
	t.Parallel()
	ranged := []string{opt(farBeside, 0, 5), opt(farInReach, 0, 120), opt(farBeyond, 120, 0)}
	player := ranged[1:]
	for name, tc := range map[string]struct {
		caster, spell string
		master        bool
		want          []string
	}{
		"a ranged spell attack, the master": {caster: "Brisa", spell: guidingBolt, master: true, want: ranged},
		"a ranged spell attack, the player": {caster: "Brisa", spell: guidingBolt, want: player},
		"a spell of rays, the master":       {caster: "Pensantus", spell: scorchingRay, master: true, want: ranged},
		"a spell of rays, the player":       {caster: "Pensantus", spell: scorchingRay, want: player},
		"a touch spell attack":              {caster: "Brisa", spell: inflictWounds, master: true},
		"a save spell":                      {caster: "Brisa", spell: sacredFlame, master: true},
		"a spell with no roll":              {caster: "Pensantus", spell: magicMissileSpell, master: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := distanceFight(t)
			a.passTo(t, e, tc.caster)
			st := spellTargetsOf(a.mustOptions(t, a.who(tc.master, tc.caster), e, tc.caster), tc.spell)
			if st == nil {
				t.Fatalf("no targets listed for %s", tc.spell)
			}
			if got := optionsText(st.GetDistances()); !slices.Equal(got, append([]string{}, tc.want...)) {
				t.Errorf("distances = %v, want %v", got, tc.want)
			}
			if got := distancesOf(targetOf2(st, "Goblin").GetAtDistance()); !slices.Equal(got, optionNames(tc.want)) {
				t.Errorf("at_distance of the Goblin = %v, want %v", got, optionNames(tc.want))
			}
		})
	}
}

// On a map the squares say the distance: nothing is listed.
func TestDistance_NothingListedOnAMap(t *testing.T) {
	t.Parallel()
	a := newDistanceParty(t)
	e := a.threeAndAGoblin(t)
	opts := a.mustOptions(t, a.caio, e, "Toren")
	for _, list := range opts.GetAttackTargets() {
		if len(list.GetDistances()) != 0 {
			t.Errorf("%s lists distances on a map", list.GetAttackKey())
		}
		for _, tg := range list.GetTargets() {
			if len(tg.GetAtDistance()) != 0 {
				t.Errorf("%s: %s has at_distance on a map", list.GetAttackKey(), tg.GetLabel())
			}
		}
	}
}
