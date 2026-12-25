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

// TestRN21_AFlybyIsNotOfferedByHand: the master's offer by hand refuses a mover in the air with Flyby, on a map and
// without one, and accepts the same creature on foot.
func TestRN21_AFlybyIsNotOfferedByHand(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name              string
		theatre, inTheAir bool
	}{
		{"an owl in the air on a map", false, true},
		{"an owl in the air without a map", true, true},
		{"an owl on foot on a map", false, false},
		{"an owl on foot without a map", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := newShapersAt(t, 8)
			e := s.flybyFight(t, tc.theatre)
			s.mustAssume(t, s.bia, s.bri, "monster:owl")
			s.execSQL(t, `UPDATE combatants SET airborne = $2 WHERE id = $1`, s.id(t, "Sálvia"), tc.inTheAir)
			_, err := s.offer(t, s.master, e, "Sálvia", "Goblin")
			if tc.inTheAir {
				wantBlockedBy(t, "the offer on an owl in the air", err, blockedNoOpportunity)
			} else if err != nil {
				t.Errorf("OfferOpportunity() on an owl on foot error = %v", err)
			}
		})
	}
}

// flybyFight is the shapers' fight, or the same creatures without a map, with Sálvia on turn.
func (s *shapers) flybyFight(t *testing.T, theatre bool) *playv1.Encounter {
	t.Helper()
	if !theatre {
		return s.fight(t)
	}
	return s.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: s.goblin.GetId()}},
		npcRolls: []int{1},
		players:  map[string]int32{"Sálvia": 20, "Irmã": 15, "Pensantus": 12, "Toren": 10},
		reveal:   []string{"Goblin"},
		theatre:  true,
	})
}
