package statblock_test

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/statblock"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

func TestAfterHit(t *testing.T) {
	t.Parallel()
	hit := &rules.ActionAttack{}
	save := &rules.ActionSave{OnHit: true}
	more := rules.HitText{More: true, After: true}
	for name, tc := range map[string]struct {
		plan           rules.ActionPlan
		downed         bool
		card, reminder bool
	}{
		"a card alone":                       {rules.ActionPlan{Attack: hit, Save: save}, false, true, false},
		"a card with more text is alone":     {rules.ActionPlan{Attack: hit, Save: save, Hit: more}, false, true, false},
		"a downed target, more text":         {rules.ActionPlan{Attack: hit, Save: save, Hit: more}, true, false, true},
		"a downed target, nothing more":      {rules.ActionPlan{Attack: hit, Save: save}, true, false, false},
		"text after the hit and no card":     {rules.ActionPlan{Attack: hit, Hit: more}, false, false, true},
		"text of the damage alone, no card":  {rules.ActionPlan{Attack: hit, Hit: rules.HitText{More: true}}, false, false, false},
		"a save with no attack is no reason": {rules.ActionPlan{Save: save, Hit: more}, false, false, false},
	} {
		if card, reminder := statblock.AfterHit(tc.plan, tc.downed); card != tc.card || reminder != tc.reminder {
			t.Errorf("%s: card %v, reminder %v", name, card, reminder)
		}
	}
}
