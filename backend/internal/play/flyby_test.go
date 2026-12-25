package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// TestRN21_FlybyProvokesNobodyInTheAir: a creature with Flyby that flies out of an enemy's reach gives nobody an
// opportunity attack, and the move's warning marks no square. The same creature on foot, and a flying creature without
// the trait, still provoke. Sálvia, in a beast's form, stands beside the Goblin and steps out of its reach.
func TestRN21_FlybyProvokesNobodyInTheAir(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, beast string
		mode        playv1.MoveMode
		provokes    bool
	}{
		{"an owl in the air", "monster:owl", modeFly, false},
		{"an owl on foot", "monster:owl", modeWalk, true},
		{"a hawk in the air", "monster:hawk", modeFly, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := newShapersAt(t, 8)
			e := s.fight(t)
			s.mustAssume(t, s.bia, s.bri, tc.beast)
			who := s.id(t, "Sálvia")
			wantWarned(t, s, e, who, tc.mode, tc.provokes)
			res, err := s.bia.combat.MoveCombatant(t.Context(), connect.NewRequest(&playv1.MoveCombatantRequest{
				CampaignId: s.campaignID, EncounterId: e.GetId(), CombatantId: who, IdempotencyKey: newKey(), Col: 6, Row: 4, Mode: tc.mode,
			}))
			if err != nil {
				t.Fatalf("MoveCombatant() error = %v", err)
			}
			if offers := s.get(t, s.master).GetOpportunityOffers(); res.Msg.GetProvoked() != tc.provokes || (len(offers) > 0) != tc.provokes {
				t.Errorf("provoked = %v with offers %v, want provoked = %v", res.Msg.GetProvoked(), offers, tc.provokes)
			}
		})
	}
}

// wantWarned checks whether the move options mark the square one step back as an attack of opportunity, for Sálvia's
// player and for the master.
func wantWarned(t *testing.T, s *shapers, e *playv1.Encounter, who string, mode playv1.MoveMode, want bool) {
	t.Helper()
	for name, u := range map[string]*user{"her player": s.bia, "the master": s.master} {
		res, err := u.combat.GetMoveOptions(t.Context(), connect.NewRequest(&playv1.GetMoveOptionsRequest{
			CampaignId: s.campaignID, EncounterId: e.GetId(), CombatantId: who, Mode: mode,
		}))
		if err != nil {
			t.Fatalf("GetMoveOptions() as %s error = %v", name, err)
		}
		warned := slices.ContainsFunc(res.Msg.GetReachable(), func(r *playv1.ReachableSquare) bool {
			return r.GetCol() == 6 && r.GetRow() == 4 && len(r.GetProvokesReactorIds()) > 0
		})
		if warned != want {
			t.Errorf("%s is warned of an attack = %v, want %v", name, warned, want)
		}
	}
}
