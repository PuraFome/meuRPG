package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A change of a combat made outside its write (the master's correction here), with the real maps module reading the fog: dbtest
// fails a read through the pool while a transaction is open (RN-02, RN-10).

func TestACorrectionInACombatGoesThroughWithAndWithoutTheFog(t *testing.T) {
	t.Parallel()
	for name, fog := range map[string]bool{"a map with the fog": true, "a map without the fog": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFogCave(t)
			f.execSQL(t, `UPDATE maps SET fog_enabled = $2 WHERE id = $1`, f.mapID, fog)
			f.fight(t)
			if got := f.correct(t, f.toren, hpIs(3)).GetHitPointsCurrent(); got != 3 {
				t.Errorf("Toren's hit points = %d, want 3", got)
			}
		})
	}
}

// A correction that ends a cloud widens what a player sees, and the map's memory of it is saved.
func TestTheMapMemoryIsSavedWhenACorrectionEndsACloud(t *testing.T) {
	t.Parallel()
	f := newFogCaveWith(t, obscureCave(t))
	e := f.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: f.ogre.GetId()}, {CharacterId: f.goblins.GetId()}},
		npcRolls: []int{2, 2},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 5},
		reveal:   []string{"Ogro", "Goblin"},
		at:       map[string][2]int32{"Toren": {6, 7}, "Pensantus": {5, 8}, "Brisa": {4, 7}, "Ogro": {22, 9}, "Goblin": {18, 5}},
	})
	f.passTo(t, e, "Pensantus")
	f.mustCastArea(t, f.ana, "Pensantus", fogCloudKey, slotOfLevel(1), at(6, 7), nil)
	f.execSQL(t, `DELETE FROM map_vision_memory WHERE map_id = $1`, f.mapID)
	f.correct(t, f.pens, hpIs(0))
	if clouds, _ := f.combatPositions(t); len(clouds) != 0 {
		t.Fatalf("cloud squares after = %d, want none", len(clouds))
	}
	if n := f.countOf(t, `SELECT count(*) FROM map_vision_memory WHERE map_id = $1 AND user_id = $2`, f.mapID, f.caio.id); n != 1 {
		t.Errorf("Toren's player has %d memories of the map, want 1", n)
	}
}

// Only a change that settles the combat is refused for a combat that keeps changing: a repeat of a committed correction and the
// correction of a character that is not in the combat answer.
func TestOnlyAChangeThatSettlesIsRefusedWhileTheCombatKeepsChanging(t *testing.T) {
	t.Parallel()
	a, e := newMortuary(t)
	if _, err := a.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Brisa"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant() error = %v", err)
	}
	correction := func(characterID string) *playv1.AdjustCharacterVitalsRequest {
		return &playv1.AdjustCharacterVitalsRequest{
			CampaignId: a.campaignID, CharacterId: characterID, IdempotencyKey: newKey(),
			ExpectedRevision: a.master.revisionOf(t, a.campaignID, characterID), HitPointsCurrent: new(int32(3)),
		}
	}
	send := func(req *playv1.AdjustCharacterVitalsRequest) error {
		_, err := a.master.play.AdjustCharacterVitals(t.Context(), connect.NewRequest(req))
		return err
	}
	done := correction(a.toren.GetId())
	if err := send(done); err != nil {
		t.Fatalf("AdjustCharacterVitals() error = %v", err)
	}
	a.h.svc.afterSightRead = func(string) {
		if _, err := a.h.pool.Exec(t.Context(), `UPDATE encounters SET revision = revision + 1 WHERE id = $1`, e.GetId()); err != nil {
			t.Errorf("change the combat: %v", err)
		}
	}
	if err := send(done); err != nil {
		t.Errorf("the repeat of a committed correction error = %v, want it answered", err)
	}
	if err := send(correction(a.bri.GetId())); err != nil {
		t.Errorf("the correction of a character outside the combat error = %v, want it made", err)
	}
	wantCode(t, "the correction of a combatant", send(correction(a.toren.GetId())), connect.CodeAborted)
}
