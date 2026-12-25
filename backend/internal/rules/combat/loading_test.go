package combat

import "testing"

func TestLoadingSpent(t *testing.T) {
	t.Parallel()
	crossbow := func(key string) LoadingLine {
		return LoadingLine{Key: key, Ammunition: "equipment:crossbow-bolt", Properties: []string{loadingProperty}}
	}
	light, hand := crossbow("equipment:crossbow-light"), crossbow("equipment:crossbow-hand")
	club := LoadingLine{Key: light.Key + ":melee"}
	repeating := LoadingLine{Key: light.Key, Properties: []string{loadingProperty}} // the infusion fires no ammunition
	second := LoadingLine{Key: "spell:x@equipment:crossbow-light", Weapon: light.Key, Ammunition: light.Ammunition, Properties: light.Properties}
	table := LoadingLine{Key: "weapon:blowgun-table", Properties: []string{loadingProperty}} // the table's own weapon, no ammunition line
	shot := Shot{Key: light.Key}
	for name, tc := range map[string]struct {
		lines []LoadingLine
		line  LoadingLine
		shots []Shot
		want  bool
	}{
		"nothing shot":                       {[]LoadingLine{light}, light, nil, false},
		"shot in the action":                 {[]LoadingLine{light}, light, []Shot{shot}, true},
		"shot as a bonus action":             {[]LoadingLine{light}, light, []Shot{{Key: light.Key, Bonus: true}}, false},
		"shot as a reaction":                 {[]LoadingLine{light}, light, []Shot{{Key: light.Key, Reaction: true}}, false},
		"shot with the extra action":         {[]LoadingLine{light}, light, []Shot{{Key: light.Key, Extra: true}}, false},
		"a legendary shot":                   {[]LoadingLine{light}, light, []Shot{{Key: light.Key, Legendary: true}}, false},
		"another weapon shot":                {[]LoadingLine{light, hand}, hand, []Shot{shot}, false},
		"another line of the weapon shot":    {[]LoadingLine{light, second}, light, []Shot{{Key: second.Key}}, true},
		"the line of a weapon already shot":  {[]LoadingLine{light, second}, second, []Shot{shot}, true},
		"the improvised line":                {[]LoadingLine{light, club}, club, []Shot{shot}, false},
		"the improvised line does not count": {[]LoadingLine{light, club}, light, []Shot{{Key: club.Key}}, false},
		"a table's weapon with loading":     {[]LoadingLine{table}, table, []Shot{{Key: table.Key}}, true},
		"the repeating infusion":             {[]LoadingLine{repeating}, repeating, []Shot{shot}, false},
	} {
		if got := LoadingSpent(tc.lines, tc.line, tc.shots); got != tc.want {
			t.Errorf("%s: LoadingSpent = %t, want %t", name, got, tc.want)
		}
	}
}
