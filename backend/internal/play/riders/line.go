package riders

import playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"

// Line is what the log line of an answered offer says.
type Line struct {
	Choice, Result string
	PushedFt       int32
	NoMap, Stopped bool
	// A creature's rider.
	ActionKey, ActionName, Duration, ConditionKey, ConditionName string
	RepeatSave, Given                                            bool
	EscapeDC                                                     int32
	// OwnersOnly is the line of a spell's hit effect.
	OwnersOnly     bool
	D20, Total, DC int32
	// CountedAs is the number the d20 counted as when a minimum raised it, and CountedSource who raised it.
	CountedAs     int32
	CountedSource string
	// SourceName is the name of the feature of a feature's offer.
	SourceName string
}

var choiceProtos = map[string]playv1.HitRiderChoice{
	Prone:       playv1.HitRiderChoice_HIT_RIDER_CHOICE_PRONE,
	Push:        playv1.HitRiderChoice_HIT_RIDER_CHOICE_PUSH,
	NoReactions: playv1.HitRiderChoice_HIT_RIDER_CHOICE_NO_REACTIONS,
	Stun:        playv1.HitRiderChoice_HIT_RIDER_CHOICE_STUN,
	Apply:       playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY,
	Pull:        playv1.HitRiderChoice_HIT_RIDER_CHOICE_PULL,
}

var resultProtos = map[string]playv1.HitRiderLogResult{
	Saved:   playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_SAVED,
	Failed:  playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_FAILED,
	Applied: playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_APPLIED,
}

// LogProto is the line of an answered offer: the target's roll (numbers) for the master and, when the target is a
// player's character, its player (RN-20: the attacker's player reads how the save ended, never an NPC's roll); the DC
// for the master, and for that player when the table shows the DC of a save (showDC).
func LogProto(r Line, numbers, showDC bool) *playv1.CombatLogHitRider {
	choice, ok := choiceProtos[r.Choice]
	if !ok {
		choice = playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE
	}
	result, ok := resultProtos[r.Result]
	if !ok {
		result = playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_DECLINED
	}
	out := &playv1.CombatLogHitRider{Choice: choice, Result: result, PushedFt: r.PushedFt, PushNoMap: r.NoMap, PushStopped: r.Stopped, Pulled: r.Choice == Pull, SourceNamePt: r.SourceName}
	if r.ActionKey != "" {
		out.ActionKey, out.ActionNamePt = r.ActionKey, r.ActionName
		if r.Given {
			out.ConditionKey, out.ConditionNamePt, out.DurationText, out.RepeatSave = r.ConditionKey, r.ConditionName, r.Duration, r.RepeatSave
		}
		if showDC { // the stat block's numbers are the master's alone
			out.EscapeDc = r.EscapeDC
		}
	}
	if r.OwnersOnly && r.ConditionName != "" { // a spell's save: the condition a failed save gave and how long it lasts
		out.ConditionNamePt, out.DurationText = r.ConditionName, r.Duration
	}
	if numbers && r.D20 > 0 {
		out.Numbers, out.D20, out.SaveTotal = true, r.D20, r.Total
		if r.CountedAs != 0 {
			out.TreatedAs, out.TreatedAsSource = new(r.CountedAs), r.CountedSource
		}
		if showDC {
			out.Dc = r.DC
		}
	}
	return out
}
