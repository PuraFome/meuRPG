package shaping

import playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"

// AppendToRound puts a line in the group of its round: the last group when it is the
// round's, else a new one.
func AppendToRound(rounds []*playv1.CombatLogRound, out *playv1.CombatLogEntry) []*playv1.CombatLogRound {
	if n := len(rounds); n == 0 || rounds[n-1].Round != out.Round {
		rounds = append(rounds, &playv1.CombatLogRound{Round: out.Round})
	}
	last := rounds[len(rounds)-1]
	last.Entries = append(last.Entries, out)
	return rounds
}
