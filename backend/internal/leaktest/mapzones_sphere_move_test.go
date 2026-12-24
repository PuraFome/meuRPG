package leaktest

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The move of the Flaming Sphere to a square a hidden creature holds reads like one to an empty square (RN-10): the
// preview, the answer, the combat, the log, the map, the table screen and the stream hints. The sphere goes onto it.

const moveCol, moveRow = sphereCol, sphereRow + 4

func (z *zoneTable) previewSphereMove(p *person, zoneID string) *playv1.PreviewSpellZoneMoveResponse {
	return must(p.combat.PreviewSpellZoneMove(z.t.Context(), rq(&playv1.PreviewSpellZoneMoveRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), ZoneId: zoneID, Origin: &playv1.SpellOrigin{Col: moveCol, Row: moveRow},
	})))
}

// sphereMove casts the sphere and moves it to the square in a world of its own, with the hidden creature on the square
// given, and returns what each reader got.
func sphereMove(t *testing.T, col, row int32) sphereCastRead {
	t.Helper()
	z := newZoneTable(t, true)
	z.forceMove(z.casterC, col, row)
	z.untilTurn(z.wizardC)
	z.cast(z.ana, z.wizardC, "spell:flaming-sphere", 2, sphereCol, sphereRow)
	zoneID := z.zonesOf(z.master)[0].GetId()
	watchers := z.streamsOf()
	out := sphereCastRead{"the preview": jsonOf(z.previewSphereMove(z.ana, zoneID))}
	out["the move's answer"] = jsonOf(must(z.ana.combat.MoveSpellZone(z.t.Context(), rq(&playv1.MoveSpellZoneRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), ZoneId: zoneID, Origin: &playv1.SpellOrigin{Col: moveCol, Row: moveRow}, IdempotencyKey: newKey(),
	}))))
	for _, p := range []*person{z.ana, z.caio} {
		out[p.name+"'s reads"] = z.read(p)
		out[p.name+"'s vision"] = jsonOf(z.vision(p, z.fogMap))
	}
	out["the table screen"] = z.screenRead()
	z.checkMoved(col)
	events := z.endAndCollect(watchers)
	for _, p := range []*person{z.ana, z.caio} {
		hints := slices.DeleteFunc(events[p], func(ev *playv1.WatchGameSessionResponse) bool { return ev.GetHeartbeat() != nil })
		out[p.name+"'s stream"] = bytesOf(hints)
	}
	for k, v := range out {
		out[k] = tileStamp.ReplaceAllString(normalizeRead(v), `"revision":0}`)
	}
	return out
}

// checkMoved is the positive control: the master reads the sphere on the picked square, with the hidden creature near.
func (z *zoneTable) checkMoved(hiddenCol int32) {
	zs := z.zonesOf(z.master)
	if len(zs) != 1 {
		z.t.Fatalf("the master reads zones %v, want the sphere", zs)
	}
	if o := zs[0].GetOrigin(); o.GetCol() != moveCol || o.GetRow() != moveRow {
		z.t.Errorf("the sphere stands at %v, want (%d,%d)", o, moveCol, moveRow)
	}
	if near := slices.Contains(zs[0].GetNearIds(), z.casterC); near != (hiddenCol != awayCol) {
		z.t.Errorf("the hidden creature at column %d is near for the master = %v", hiddenCol, near)
	}
}

func TestAMoveOfTheSphereReadsTheSameWithAHiddenCreatureOnItOrNear(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	first := sphereMove(t, awayCol, awayRow)
	for name, col := range map[string]int32{"on the square": moveCol, "5 feet from it": moveCol + 1} {
		got := sphereMove(t, col, moveRow)
		for k, want := range first {
			if got[k] != want {
				t.Errorf("%s: %s differs:\n--- far away\n%s\n--- %s\n%s", name, k, want, name, got[k])
			}
		}
	}
}
