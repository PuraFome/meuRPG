package leaktest

import (
	"strings"
	"testing"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The mark "Pela audição ou pelo olfato" of an action of the open scene is read by the master alone (RN-10).
func TestTheNotBySightMarkOfASceneActionIsTheMasters(t *testing.T) {
	w := newWorld(t)
	ctx, point := t.Context(), w.pts["scene-open"]
	must(w.master.maps.AddSceneAction(ctx, rq(&mapsv1.AddSceneActionRequest{
		CampaignId: w.campaign, MapId: point.GetMapId(), PointId: point.GetId(), Key: "skill:perception", Name: w.secrets.public("by-ear-action"), NotBySight: true,
	})))
	read := func(p *person) string {
		return jsonOf(must(p.play.GetOpenScene(ctx, rq(&playv1.GetOpenSceneRequest{CampaignId: w.campaign}))))
	}
	const mark = `"notBySight"`
	requireHolds(t, w.master.name, "the open scene", read(w.master), []string{mark})
	for _, p := range []*person{w.ana, w.caio} {
		text := read(p)
		requireHolds(t, p.name, "the open scene", text, []string{"by-ear-action"})
		if strings.Contains(text, mark) {
			t.Errorf("%s reads the mark: %s", p.name, text)
		}
	}
}
