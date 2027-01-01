package leaktest

import (
	"regexp"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Flaming Sphere asks who is near its square, and a creature the caster's player does not see holds no square for them
// (RN-10). A hidden creature on the picked square, or 5 feet from it, reads the same as one far away: the preview, the
// cast, the combat, the log, the map, the table screen and the stream hints. The hidden creature is the NPC wizard of
// the fog rows, moved about by the master.

const (
	sphereCol, sphereRow = 12, 5
	awayCol, awayRow     = 14, 11
)

// sphereSpots are where the hidden creature stands in each case: the first is the one the others are compared with.
var sphereSpots = []struct {
	name     string
	col, row int32
}{{"far away", awayCol, awayRow}, {"on the square", sphereCol, sphereRow}, {"5 feet from it", sphereCol + 1, sphereRow}}

func (z *zoneTable) previewSphere(p *person) (*playv1.PreviewSpellAreaResponse, error) {
	res, err := p.combat.PreviewSpellArea(z.t.Context(), rq(&playv1.PreviewSpellAreaRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CasterId: z.wizardC, SpellKey: "spell:flaming-sphere", Slot: &playv1.SpellSlot{Level: 2},
		Area: &playv1.PreviewSpellAreaRequest_Origin{Origin: &playv1.SpellOrigin{Col: sphereCol, Row: sphereRow}},
	}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func (z *zoneTable) mustPreviewSphere(p *person) *playv1.PreviewSpellAreaResponse {
	res, err := z.previewSphere(p)
	if err != nil {
		z.t.Fatalf("%s's PreviewSpellArea: %v", p.name, err)
	}
	return res
}

func (z *zoneTable) screenRead() string {
	return jsonOf(must(z.master.screen.GetTableScreen(z.t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: z.campaign}))))
}

func TestAPreviewOfTheSphereReadsNoHiddenCreature(t *testing.T) {
	z := newZoneTable(t, true)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	z.untilTurn(z.wizardC)
	var first *playv1.PreviewSpellAreaResponse
	var refusal string
	for _, spot := range sphereSpots {
		z.forceMove(z.casterC, spot.col, spot.row)
		res := z.mustPreviewSphere(z.ana)
		_, err := z.previewSphere(z.caio)
		if err == nil {
			t.Fatal("another player previews the caster's spell")
		}
		if first == nil {
			first, refusal = res, err.Error()
			continue
		}
		if !proto.Equal(first, res) || err.Error() != refusal {
			t.Errorf("%s: the preview = %v (%v), far away it was %v (%v)", spot.name, res, err, first, refusal)
		}
	}
	// The positive control: the master reads the hidden creature near.
	var ids []string
	for _, tg := range z.mustPreviewSphere(z.master).GetTargets() {
		ids = append(ids, tg.GetCombatantId())
	}
	if !slices.Contains(ids, z.casterC) {
		t.Errorf("the master's preview targets = %v, want the hidden creature near", ids)
	}
}

// tileStamp is the number of a tile of the map's picture: it is made of the image's id too, which is another in each world.
var tileStamp = regexp.MustCompile(`"revision":\d+}`)

// sphereCastRead is what each reader got of a cast, ids and times blanked.
type sphereCastRead map[string]string

// sphereCast plays the cast on the point picked in a world of its own, with the hidden creature on the square given.
func sphereCast(t *testing.T, col, row, pickCol, pickRow int32) sphereCastRead {
	t.Helper()
	z := newZoneTable(t, true)
	z.forceMove(z.casterC, col, row)
	z.untilTurn(z.wizardC)
	watchers := z.streamsOf()
	cast := z.cast(z.ana, z.wizardC, "spell:flaming-sphere", 2, pickCol, pickRow)
	out := sphereCastRead{"the cast's answer": jsonOf(cast)}
	for _, p := range []*person{z.ana, z.caio} {
		out[p.name+"'s reads"] = z.read(p)
		out[p.name+"'s vision"] = jsonOf(z.vision(p, z.fogMap))
	}
	out["the table screen"] = z.screenRead()
	if zs := z.zonesOf(z.master); len(zs) != 1 {
		t.Fatalf("the master reads zones %v, want the sphere", zs)
	} else if near := slices.Contains(zs[0].GetNearIds(), z.casterC); near != (col != awayCol) {
		t.Errorf("the hidden creature at (%d,%d) is near for the master = %v", col, row, near)
	}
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

func TestACastOfTheSphereReadsTheSameWithAHiddenCreatureOnItOrNear(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	first := sphereCast(t, sphereSpots[0].col, sphereSpots[0].row, sphereCol, sphereRow)
	for _, spot := range sphereSpots[1:] {
		got := sphereCast(t, spot.col, spot.row, sphereCol, sphereRow)
		for k, want := range first {
			if got[k] != want {
				t.Errorf("%s: %s differs:\n--- far away\n%s\n--- %s\n%s", spot.name, k, want, spot.name, got[k])
			}
		}
	}
}

// A point past the edge of the map comes into being on the near side. Neither the preview of it nor the cast's answer
// says whether a hidden creature stands where the sphere lands or 5 feet from there.
func TestAPointPastTheEdgeReadsNoHiddenCreature(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	// The squares 5 feet from the point picked hold both places the creature stands on, and so do those of where it lands.
	const pickCol, pickRow = -1, wizardRow
	spots := []struct {
		name     string
		col, row int32
	}{{"far away", awayCol, awayRow}, {"where it lands", 0, wizardRow}, {"5 feet from there", 0, wizardRow + 1}}
	var preview string
	var cast sphereCastRead
	for _, spot := range spots {
		z := newZoneTable(t, true)
		z.forceMove(z.casterC, spot.col, spot.row)
		z.untilTurn(z.wizardC)
		res := must(z.ana.combat.PreviewSpellArea(t.Context(), rq(&playv1.PreviewSpellAreaRequest{
			CampaignId: z.campaign, EncounterId: z.enc.GetId(), CasterId: z.wizardC, SpellKey: "spell:flaming-sphere", Slot: &playv1.SpellSlot{Level: 2},
			Area: &playv1.PreviewSpellAreaRequest_Origin{Origin: &playv1.SpellOrigin{Col: pickCol, Row: pickRow}},
		})))
		got, read := jsonOf(res), sphereCast(t, spot.col, spot.row, pickCol, pickRow)
		if cast == nil {
			preview, cast = got, read
			continue
		}
		if got != preview {
			t.Errorf("%s: the preview = %s, far away it was %s", spot.name, got, preview)
		}
		for k, want := range cast {
			if read[k] != want {
				t.Errorf("%s: %s differs:\n--- far away\n%s\n--- %s\n%s", spot.name, k, want, spot.name, read[k])
			}
		}
	}
}
