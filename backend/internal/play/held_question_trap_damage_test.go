package play

import (
	"testing"
	"time"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// A trap's damage the master applies while a combat runs is a change of the combat too (RN-02, RN-31): a character it takes to
// 0 hit points can no longer take an opportunity offer or keep a readied spell, and their questions end with them.

// trapDrops plants a trap's damage that waits for the master, enough to take the character to 0 hit points, and applies it.
func (a *armed) trapDrops(t *testing.T, c *charactersv1.Character) {
	t.Helper()
	d, err := playdb.New(a.h.pool).InsertTrapDamage(t.Context(), playdb.InsertTrapDamageParams{
		GameSessionID: a.master.liveSession(t, a.campaignID).GetGameSession().GetId(), TrapPointID: newKey(), FireID: newKey(),
		CharacterID: c.GetId(), DiceCount: 1, DiceSides: 6, DamageType: "damage-type:piercing", Faces: []int32{6},
		RollTotal: 100, Amount: 100, CreatedAt: time.Now(),
	})
	if err != nil {
		t.Fatalf("InsertTrapDamage() error = %v", err)
	}
	if _, err := a.master.play.ApplyTrapDamage(t.Context(), connect.NewRequest(&playv1.ApplyTrapDamageRequest{
		CampaignId: a.campaignID, TrapDamageId: d.ID, IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("ApplyTrapDamage() error = %v", err)
	}
}

func TestATrapThatDropsTheReactorEndsTheOfferAndTheQuestionOfItsAttack(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		die  bool
		d20s []int
	}{
		{"Lucky", false, []int{1, 1}},
		{"a Bardic die", true, []int{10, 12}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			table := newOfferStrikeTable(t, "")
			party, holdID := table.spendInspirationOnTheStrike(t, tc.die, tc.d20s)
			table.trapDrops(t, table.toren)
			wantEndedOnce(t, party, holdID, true)
			table.wantOfferOver(t)
		})
	}
}

func TestATrapThatDropsTheReactorEndsAnOfferNotAnsweredYet(t *testing.T) {
	t.Parallel()
	table := newOfferStrikeTable(t, "")
	table.trapDrops(t, table.toren)
	table.wantOfferOver(t)
}

func TestATrapThatDropsTheCasterEndsTheReadiedSpellQuestion(t *testing.T) {
	t.Parallel()
	for _, c := range []readiedCaster{readiedCantrip, readiedBolt} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			q := askReadied(t, c)
			caster := q.pens
			if q.caster.label == "Brisa" {
				caster = q.bri
			}
			q.trapDrops(t, caster)
			if q.readiedOpen(t, c.label) {
				t.Error("the READIED window is still open with the spell lost")
			}
			wantEndedOnce(t, q.party, q.holdID, true)
			wantCastersNextRoll(t, q, true)
			wantMasterPassesTheTurn(t, q.armed, q.e)
		})
	}
}
