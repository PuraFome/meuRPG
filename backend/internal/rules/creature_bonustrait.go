package rules

import (
	"regexp"
	"strings"

	"github.com/PuraFome/meuRPG/backend/internal/rules/srd51"
)

// The two ways a trait of the SRD says an attack is a bonus action: "a bonus action to move up to half its speed and
// make a bite attack" (Rampage), and "make one bite attack against it as a bonus action" or "make another attack with
// its hooves against it as a bonus action" (Pounce, Trampling Charge). Each names the line in one sentence.
var bonusTraitRes = []*regexp.Regexp{
	regexp.MustCompile(`bonus action[^.]*\bmake a (\w+) attack`),
	regexp.MustCompile(`\bmake (?:one|another) (?:(\w+) attack|attack with its (\w+))[^.]*\bas a bonus action`),
}

// bonusTraitOf is the name of the trait of the stat block that lets the creature make its action of that name as a
// bonus action, "" for none. It reads the trait's text; what entitles the creature (a kill, a prone target) is the
// master's to judge.
func bonusTraitOf(m *srd51.Monster, action string) string {
	for _, trait := range m.SpecialAbilities {
		for _, re := range bonusTraitRes {
			if found := re.FindStringSubmatch(trait.Desc); found != nil && strings.EqualFold(action, strings.Join(found[1:], "")) {
				return trait.Name
			}
		}
	}
	return ""
}
