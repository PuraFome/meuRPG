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
}

// An edit keeps the mark, sets it and clears it; a new key other than Perception takes it off.
func TestAnEditKeepsOrClearsTheNotBySightMark(t *testing.T) {
	t.Parallel()
	s := newScenes(t, true)
	a := s.master.addAction(s.campaign, s.mapID, s.point.GetId(), "skill:perception", "", 0)
	for _, step := range []struct {
		name string
		edit func(*mapsv1.UpdateSceneActionRequest)
		code connect.Code
		mark bool
	}{
		{"marking alone", func(r *mapsv1.UpdateSceneActionRequest) { r.NotBySight = new(true) }, 0, true},
		{"a rename", func(r *mapsv1.UpdateSceneActionRequest) { r.Name = new("Ouvir") }, 0, true},
		{"unmarking alone", func(r *mapsv1.UpdateSceneActionRequest) { r.NotBySight = new(false) }, 0, false},
		{"marking again", func(r *mapsv1.UpdateSceneActionRequest) { r.NotBySight = new(true) }, 0, true},
		{"marking a Stealth check", func(r *mapsv1.UpdateSceneActionRequest) { r.Key, r.NotBySight = new("skill:stealth"), new(true) }, connect.CodeInvalidArgument, false},
		{"a new key", func(r *mapsv1.UpdateSceneActionRequest) { r.Key = new("skill:stealth") }, 0, false},
		{"back to Perception", func(r *mapsv1.UpdateSceneActionRequest) { r.Key = new("skill:perception") }, 0, false},
	} {
		res, err := s.update(s.master, a, step.edit)
		if step.code != 0 {
			if connect.CodeOf(err) != step.code {
				t.Errorf("%s: error = %v, want %v", step.name, err, step.code)
			}
			continue
		}
		if err != nil || res.GetAction().GetNotBySight() != step.mark {
			t.Errorf("%s: %v, %v; want the mark %v", step.name, res.GetAction(), err, step.mark)
		}
	}
}
