package command

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// What a commanded creature's turn offers: no standard action, feature, extra action or contest, and the actions of
// text of its entry.

// Own leaves in the options only what such a creature has: its attacks and jumps, and the actions of text.
func Own(opts *rulesv1.TurnOptions, texts []rules.ActionPlan) {
	opts.StandardActions, opts.FeatureActions = nil, nil
	for _, t := range texts {
		opts.StandardActions = append(opts.StandardActions, &rulesv1.ActionOption{
			Action:  &rulesv1.Action{Key: t.Key, NamePt: t.NamePT, Economy: rulesv1.ActionEconomy_ACTION_ECONOMY_ACTION},
			Enabled: true, TextPt: t.Text,
		})
	}
}

// Without takes from the answer of the turn options the extra action and the contests.
func Without(res *playv1.GetTurnOptionsResponse) {
	res.ExtraAction, res.ContestAttackOptions = nil, nil
}
