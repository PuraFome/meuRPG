package zonedef

// notOneCube are the SRD spells whose cube at a distance is not one cube on the ground, each with why: they keep the
// caster's list.
var notOneCube = map[string]string{
	"spell:fire-storm":         "up to ten cubes",
	"spell:teleport":           "the caster chooses who goes",
	"spell:creation":           "the size of an object",
	"spell:conjure-elemental":  "where the elemental comes from",
	"spell:antipathy-sympathy": "a creature, an object or an area",
	"spell:control-water":      "its save and damage are of the whirlpool alone",
}
