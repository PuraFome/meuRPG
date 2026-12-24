// Package riders is the rules of what a hit offers, over plain values: which offers a hit of the monk opens, which
// choice an offer takes, the save of a choice and the line an answered offer writes (#869).
package riders

import (
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

// The monk's offers (SRD 5.1, Monk). Open Hand technique (Way of the Open Hand, level 3): whenever the monk hits
// with one of the attacks Flurry of Blows grants, it may impose one effect on the target: a Dexterity save or be
// knocked prone, a Strength save or be pushed up to 15 ft, or no reactions until the end of the monk's next turn.
// Stunning Strike (level 5): on a melee weapon hit, 1 ki point; the target makes a Constitution save or is stunned
// until the end of the monk's next turn. Both use the ki save DC. A hit that qualifies opens one offer (hit_riders)
// per rider, open until answered or the round ends. The server rolls the target's save, as it does for a spell.

// The kinds of an offer, as hit_riders keeps them. Creature is the rider of a creature's attack, Reminder what an
// attack's text says after the hit.
const (
	OpenHand = "open_hand"
	Stunning = "stunning_strike"
	Creature = "creature"
	Reminder = "reminder"
)

// The choices of an answer, as the row and the event keep them.
const (
	Prone       = "prone"
	Push        = "push"
	NoReactions = "no_reactions"
	Stun        = "stun"
	Decline     = "decline"
	Apply       = "apply"
)

// How an answered offer ended.
const (
	Saved    = "saved"
	Failed   = "failed"
	Applied  = "applied"
	Declined = "declined"
)

// conditionStunned and conditionProne are the conditions a choice puts on a target that fails its save.
const (
	conditionStunned = "condition:stunned"
	conditionProne   = "condition:prone"
)

// Monk says which of the monk's offers a hit opens: Open Hand for a Flurry of Blows hit, Stunning Strike for a
// melee weapon hit; only a player's character with the feature.
func Monk(player bool, attack link.Attack, traits link.Traits, flurry bool) []string {
	if !player || attack.Spell || !attack.Melee || attack.Save || traits.KiSaveDC <= 0 {
		return nil
	}
	var out []string
	if flurry && traits.OpenHand {
		out = append(out, OpenHand)
	}
	if traits.StunningStrike {
		out = append(out, Stunning)
	}
	return out
}

// KindProto is the kind of an offer in the API.
func KindProto(kind string) playv1.HitRiderKind {
	switch kind {
	case OpenHand:
		return playv1.HitRiderKind_HIT_RIDER_KIND_OPEN_HAND
	case Creature:
		return playv1.HitRiderKind_HIT_RIDER_KIND_CREATURE
	case Reminder:
		return playv1.HitRiderKind_HIT_RIDER_KIND_REMINDER
	}
	return playv1.HitRiderKind_HIT_RIDER_KIND_STUNNING_STRIKE
}

var choices = map[playv1.HitRiderChoice]string{
	playv1.HitRiderChoice_HIT_RIDER_CHOICE_PRONE:        Prone,
	playv1.HitRiderChoice_HIT_RIDER_CHOICE_PUSH:         Push,
	playv1.HitRiderChoice_HIT_RIDER_CHOICE_NO_REACTIONS: NoReactions,
	playv1.HitRiderChoice_HIT_RIDER_CHOICE_STUN:         Stun,
	playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY:        Apply,
}

// ChoiceOf reads the choice of an answer to an offer of the kind; false for one the offer does not have. Every
// offer may be declined.
func ChoiceOf(kind string, in playv1.HitRiderChoice) (string, bool) {
	if in == playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE {
		return Decline, true
	}
	choice := choices[in]
	ok := (kind == Creature && choice == Apply) || (kind == OpenHand && slices.Contains([]string{Prone, Push, NoReactions}, choice)) ||
		(kind == Stunning && choice == Stun)
	return choice, ok
}

// SaveAbility is the ability of the target's save for a choice ("" for none).
func SaveAbility(choice string) string {
	switch choice {
	case Prone:
		return "dex"
	case Push:
		return "str"
	case Stun:
		return "con"
	}
	return ""
}

// Against is what the saving throw of a choice is against: the condition the choice puts on a target that fails it.
func Against(choice string) []string {
	switch choice {
	case Prone:
		return []string{conditionProne}
	case Stun:
		return []string{conditionStunned}
	}
	return nil
}
