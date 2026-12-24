package statblock

import (
	"strings"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// What a stat block says of an attack's offer and of a monster's traits, over plain values.

// DecorateOffer writes on a hit rider's offer what the stat block says of its attack.
func DecorateOffer(o *playv1.HitRiderOffer, plan rules.ActionPlan, reminder bool) {
	o.ActionNamePt = Name(plan)
	if reminder {
		o.Text, o.NoDamage = plan.Text, plan.Figures.None
		return
	}
	if plan.Hit.More {
		o.Text = plan.Text
	}
	if sv := plan.Save; sv != nil {
		o.SaveDc, o.ConditionKey, o.ConditionNamePt = conv.Int32(sv.DC), sv.ConditionKey, sv.ConditionNamePT
	}
	if hc := plan.HitCondition; hc != nil {
		o.EscapeDc, o.ConditionKey, o.ConditionNamePt = conv.Int32(hc.EscapeDC), hc.ConditionKey, hc.ConditionNamePT
	}
}

// SunTrait is the sunlight trait the stat block of a monster has, none for a key that is not one.
func SunTrait(content *rules.Content, monsterKey string) playv1.SunlightTrait {
	d, ok := content.MonsterDerived(monsterKey)
	if !ok {
		return playv1.SunlightTrait_SUNLIGHT_TRAIT_UNSPECIFIED
	}
	for _, f := range d.Features {
		switch {
		case strings.HasSuffix(f.Key, "#sunlight-weakness"):
			return playv1.SunlightTrait_SUNLIGHT_TRAIT_WEAKNESS
		case strings.HasSuffix(f.Key, "#sunlight-sensitivity"):
			return playv1.SunlightTrait_SUNLIGHT_TRAIT_SENSITIVITY
		}
	}
	return playv1.SunlightTrait_SUNLIGHT_TRAIT_UNSPECIFIED
}
