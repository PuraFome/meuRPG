package zonedef

import (
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// MaxListed is how many creatures one call may list in an area of a combat without a map.
const MaxListed = 200

// OfAPI reads a list as a request sends it, repeats and all.
func OfAPI(list []*playv1.SpellZoneMember) Members {
	m := make(Members, len(list))
	for i, x := range list {
		m[i] = Member{ID: x.GetCombatantId(), Near: x.GetNear()}
	}
	return m
}

// WellFormed says the list is no longer than MaxListed and names each creature once.
func (m Members) WellFormed() bool {
	if len(m) > MaxListed {
		return false
	}
	seen := map[string]bool{}
	for _, x := range m {
		if seen[x.ID] {
			return false
		}
		seen[x.ID] = true
	}
	return true
}

// AnyNear says the list puts a creature in the second group.
func (m Members) AnyNear() bool {
	return slices.ContainsFunc(m, func(x Member) bool { return x.Near })
}

// HasNear says the zone has a second group: the burning side of a wall, or who is near the area.
func (d Def) HasNear() bool { return d.Kind == Wall || d.NearFt > 0 }

// Grouped is the list in the groups the zone has: for an area that asks who is near it, everyone listed is near, never
// inside.
func (d Def) Grouped(m Members) Members {
	if d.NearFt == 0 {
		return m
	}
	out := slices.Clone(m)
	for i := range out {
		out[i].Near = true
	}
	return out
}

// Only is the list of the creatures keep takes.
func (m Members) Only(keep func(id string) bool) Members {
	return slices.DeleteFunc(slices.Clone(m), func(x Member) bool { return !keep(x.ID) })
}

// Unknown are the listed creatures keep does not take.
func (m Members) Unknown(keep func(id string) bool) []string {
	var out []string
	for _, x := range m {
		if !keep(x.ID) {
			out = append(out, x.ID)
		}
	}
	return out
}

// Resolve is the list a change from current to asked leaves. A creature the zone spares that was listed already leaves;
// ok is false when asked adds one.
func Resolve(current, asked Members, spared func(id string) bool) (Members, bool) {
	out := Members{}
	for _, x := range asked {
		switch {
		case !spared(x.ID):
			out = append(out, x)
		case !current.Has(x.ID):
			return nil, false
		}
	}
	return out, true
}

// Changed are the creatures whose place in the list is not the same after: who entered, who went near and who left.
func Changed(before, after Members) []string {
	entered, nowNear, left := Diff(before, after)
	return slices.Concat(entered, nowNear, left)
}

// Edit is what a change of the list did, as the event of the master's edit keeps it.
type Edit struct {
	// Added came inside, Near came into the second group, and Removed are in neither group after. Nobody is in two of them.
	Added   []string  `json:"added,omitempty"`
	Removed []string  `json:"removed,omitempty"`
	Near    []string  `json:"near,omitempty"`
	Brought []Brought `json:"brought,omitempty"`
}

// Brought is what the zone did to a creature put in a group it was not in.
type Brought struct {
	ID      string `json:"id"`
	Outcome int32  `json:"outcome"`
}

// EditOf is the change from before to after, with what it brought to nobody yet.
func EditOf(before, after Members) *Edit {
	added, near, removed := Diff(before, after)
	return &Edit{Added: added, Removed: removed, Near: near}
}

// Line is the edit as the log tells it.
func (e *Edit) Line() *playv1.CombatLogZoneMembers {
	return &playv1.CombatLogZoneMembers{AddedIds: e.Added, RemovedIds: e.Removed, NearIds: e.Near}
}

// Answer is what the zone did to each creature, as the call answers it.
func (e *Edit) Answer() []*playv1.SpellZoneMemberAdded {
	if e == nil {
		return nil
	}
	var out []*playv1.SpellZoneMemberAdded
	for _, b := range e.Brought {
		out = append(out, &playv1.SpellZoneMemberAdded{CombatantId: b.ID, Outcome: playv1.SpellZoneMemberOutcome(b.Outcome)})
	}
	return out
}

// Outcome is what entering the list brought: already, the zone had caught the creature on this turn; caught, it has
// now; noSave, the catch asks no saving throw.
func Outcome(already, caught, noSave bool) playv1.SpellZoneMemberOutcome {
	switch {
	case already:
		return playv1.SpellZoneMemberOutcome_SPELL_ZONE_MEMBER_OUTCOME_ASKED_ALREADY
	case !caught:
		return playv1.SpellZoneMemberOutcome_SPELL_ZONE_MEMBER_OUTCOME_NOT_ASKED
	case noSave:
		return playv1.SpellZoneMemberOutcome_SPELL_ZONE_MEMBER_OUTCOME_DAMAGE_DUE
	}
	return playv1.SpellZoneMemberOutcome_SPELL_ZONE_MEMBER_OUTCOME_SAVE_ASKED
}
