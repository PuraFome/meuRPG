package contestrule

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The values of combat_contests' columns.
const (
	KindContest  = "contest"
	KindEscapeDC = "escape_dc"

	PurposeGrapple = "grapple"
	PurposeShove   = "shove"
	PurposeEscape  = "escape"

	AwaitingDefender = "awaiting_defender"
	AwaitingOutcome  = "awaiting_outcome"
	Resolved         = "resolved"
	Closed           = "closed"

	WinnerInitiator = "initiator"
	WinnerDefender  = "defender"
	WinnerTie       = "tie"

	ShoveProne  = "prone"
	ShovePush   = "push"
	ShoveStays  = "stays"
	HidePending = "pending"
	HideApplied = "applied"
	HideRefused = "refused"

	HelpCheck  = "check"
	HelpAttack = "attack"
)

// The condition keys and the skills the contests read.
const (
	CondGrappled   = "condition:grappled"
	CondProne      = "condition:prone"
	CondPoisoned   = "condition:poisoned"
	condBlinded    = "condition:blinded"
	SkillAthletics = "skill:athletics"
	SkillAcrobat   = "skill:acrobatics"
	SkillStealth   = "skill:stealth"
	SkillPercept   = "skill:perception"
	ActionHide     = "standard:hide"
	ActionHelp     = "standard:help"
)

// SkillEnum is the API's skill of a contest for the content key of a skill, unspecified for any other.
func SkillEnum(key string) playv1.ContestSkill {
	switch key {
	case SkillAthletics:
		return playv1.ContestSkill_CONTEST_SKILL_ATHLETICS
	case SkillAcrobat:
		return playv1.ContestSkill_CONTEST_SKILL_ACROBATICS
	}
	return playv1.ContestSkill_CONTEST_SKILL_UNSPECIFIED
}

// SkillKeyOf is the content key of a contest skill, "" for none.
func SkillKeyOf(s playv1.ContestSkill) string {
	switch s {
	case playv1.ContestSkill_CONTEST_SKILL_ATHLETICS:
		return SkillAthletics
	case playv1.ContestSkill_CONTEST_SKILL_ACROBATICS:
		return SkillAcrobat
	case playv1.ContestSkill_CONTEST_SKILL_UNSPECIFIED:
	}
	return ""
}

// KindProto is the API's kind of a stored contest: a fixed escape DC or two rolls.
func KindProto(k string) playv1.ContestKind {
	if k == KindEscapeDC {
		return playv1.ContestKind_CONTEST_KIND_ESCAPE_DC
	}
	return playv1.ContestKind_CONTEST_KIND_CONTEST
}

// PurposeProto is the API's purpose of a stored contest: grapple, shove or escape.
func PurposeProto(p string) playv1.ContestPurpose {
	switch p {
	case PurposeGrapple:
		return playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE
	case PurposeShove:
		return playv1.ContestPurpose_CONTEST_PURPOSE_SHOVE
	case PurposeEscape:
		return playv1.ContestPurpose_CONTEST_PURPOSE_ESCAPE
	}
	return playv1.ContestPurpose_CONTEST_PURPOSE_UNSPECIFIED
}

// StatusProto is the API's state of a stored contest.
func StatusProto(s string) playv1.ContestStatus {
	switch s {
	case AwaitingDefender:
		return playv1.ContestStatus_CONTEST_STATUS_AWAITING_DEFENDER
	case AwaitingOutcome:
		return playv1.ContestStatus_CONTEST_STATUS_AWAITING_OUTCOME
	case Resolved:
		return playv1.ContestStatus_CONTEST_STATUS_RESOLVED
	case Closed:
		return playv1.ContestStatus_CONTEST_STATUS_CLOSED
	}
	return playv1.ContestStatus_CONTEST_STATUS_UNSPECIFIED
}

// WinnerProto is the API's winner of a stored contest, unspecified while it has none.
func WinnerProto(w string) playv1.ContestWinner {
	switch w {
	case WinnerInitiator:
		return playv1.ContestWinner_CONTEST_WINNER_INITIATOR
	case WinnerDefender:
		return playv1.ContestWinner_CONTEST_WINNER_DEFENDER
	case WinnerTie:
		return playv1.ContestWinner_CONTEST_WINNER_TIE
	}
	return playv1.ContestWinner_CONTEST_WINNER_UNSPECIFIED
}

// ShoveProto is the API's outcome of a shove the attacker won.
func ShoveProto(o string) playv1.ShoveOutcome {
	switch o {
	case ShoveProne:
		return playv1.ShoveOutcome_SHOVE_OUTCOME_PRONE
	case ShovePush:
		return playv1.ShoveOutcome_SHOVE_OUTCOME_PUSH
	case ShoveStays:
		return playv1.ShoveOutcome_SHOVE_OUTCOME_STAYS
	}
	return playv1.ShoveOutcome_SHOVE_OUTCOME_UNSPECIFIED
}

// HideStatusProto is the API's state of a hide attempt.
func HideStatusProto(s string) playv1.HideAttemptStatus {
	switch s {
	case HidePending:
		return playv1.HideAttemptStatus_HIDE_ATTEMPT_STATUS_PENDING
	case HideApplied:
		return playv1.HideAttemptStatus_HIDE_ATTEMPT_STATUS_APPLIED
	case HideRefused:
		return playv1.HideAttemptStatus_HIDE_ATTEMPT_STATUS_REFUSED
	}
	return playv1.HideAttemptStatus_HIDE_ATTEMPT_STATUS_UNSPECIFIED
}
