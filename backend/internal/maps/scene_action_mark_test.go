package maps

import (
	"testing"

	"connectrpc.com/connect"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
)

// The mark "Pela audição ou pelo olfato" of a scene action (not_by_sight): only a Perception check takes it, every copy
// of the master's keeps it and a player's copy does not carry it.

func TestTheNotBySightMarkOfASceneAction(t *testing.T) {
	t.Parallel()
	s := newScenes(t, true)
	s.master.setPointRevealed(s.campaign, s.point, true)
	add := func(key string) (*mapsv1.AddSceneActionResponse, error) {
		res, err := s.master.maps.AddSceneAction(t.Context(), connect.NewRequest(&mapsv1.AddSceneActionRequest{
			CampaignId: s.campaign, MapId: s.mapID, PointId: s.point.GetId(), Key: key, NotBySight: true,
		}))
		if err != nil {
			return nil, err
		}
		return res.Msg, nil
	}
	if _, err := add("skill:investigation"); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("an Investigation check marked: error = %v, want invalid_argument", err)
	}
	added, err := add("skill:perception")
	if err != nil {
		t.Fatalf("AddSceneAction() error = %v", err)
	}
	a := added.GetAction()
	read := func(u *user) bool {
		actions := pointByID(u.mustGetMap(s.campaign, s.mapID), s.point.GetId()).GetSceneActions()
		if len(actions) != 1 {
			t.Fatalf("the point's actions = %v, want the one", actions)
		}
		return actions[0].GetNotBySight()
	}
	if !a.GetNotBySight() || !added.GetActions()[0].GetNotBySight() || !read(s.master) {
		t.Errorf("the master's copies of %v lack the mark", a)
	}
	if read(s.ana) {
		t.Errorf("a player's map read carries the mark")
	}
	update := func(edit func(*mapsv1.UpdateSceneActionRequest)) (bool, error) {
		res, err := s.update(s.master, a, edit)
		return res.GetAction().GetNotBySight(), err
	}
	if marked, err := update(func(r *mapsv1.UpdateSceneActionRequest) { r.Name = new("Ouvir") }); err != nil || !marked {
		t.Errorf("after a rename: mark = %v, %v; want it kept", marked, err)
	}
	if marked, err := update(func(r *mapsv1.UpdateSceneActionRequest) { r.NotBySight = new(false) }); err != nil || marked {
		t.Errorf("after unmarking alone: mark = %v, %v; want none", marked, err)
	}
	if marked, err := update(func(r *mapsv1.UpdateSceneActionRequest) { r.NotBySight = new(true) }); err != nil || !marked {
		t.Errorf("after marking alone: mark = %v, %v; want it", marked, err)
	}
	if _, err := update(func(r *mapsv1.UpdateSceneActionRequest) {
		r.Key, r.NotBySight = new("skill:stealth"), new(true)
	}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("marking a Stealth check: error = %v, want invalid_argument", err)
	}
	if marked, err := update(func(r *mapsv1.UpdateSceneActionRequest) { r.Key = new("skill:stealth") }); err != nil || marked {
		t.Errorf("after the key changed: mark = %v, %v; want it cleared", marked, err)
	}
	if marked, err := update(func(r *mapsv1.UpdateSceneActionRequest) { r.Key = new("skill:perception") }); err != nil || marked {
		t.Errorf("back to Perception: mark = %v, %v; want it to stay cleared", marked, err)
	}
}
