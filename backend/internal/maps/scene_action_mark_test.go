package maps

import (
	"testing"

	pkgv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaignpackage/v1"
)

// A package keeps the mark of a Perception action alone: another key drops it, and a package written before the field
// has none.
func TestAPackagesMarkStaysOnPerceptionAlone(t *testing.T) {
	t.Parallel()
	s := newScenes(t, false)
	pt := &stagedPoint{}
	ok := (&mapsPart{s: s.h.svc}).stageScene(nil, pt, &pkgv1.PackagePoint{Actions: []*pkgv1.PackageAction{
		{Key: perceptionKey, NotBySight: true},
		{Key: "skill:stealth", NotBySight: true},
		{Key: perceptionKey},
	}}, pkgv1.PackageProblemKind_PACKAGE_PROBLEM_KIND_UNSPECIFIED)
	if !ok || len(pt.actions) != 3 || !pt.actions[0].notBySight || pt.actions[1].notBySight || pt.actions[2].notBySight {
		t.Errorf("staged actions = %+v (ok %v), want the mark on the first alone", pt.actions, ok)
	}
}
