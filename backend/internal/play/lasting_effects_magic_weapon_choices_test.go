package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Magic Weapon: the weapons the app offers for each target (WeaponChoice), by who reads.

const sentry = "Sentinela"

// newSentryParty is Toren with a +1 battleaxe and a shortbow, and an NPC with a rapier on a sheet.
func newSentryParty(t *testing.T) (*armed, *charactersv1.Character) {
	t.Helper()
	a := newWeaponParty(t, []string{battleaxe, shortbowKey}, plusOneAxe)
	guard := a.master.armedSheet(t, a.campaignID, sentry, charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, []string{rapier}, nil)
	a.onStage(t, guard) // the targets of a cast outside a combat are the party and the NPCs on the stage
	return a, guard
}

// wantEligible checks the weapons offered as eligible, and that the others are offered as not.
func wantEligible(t *testing.T, what string, choices []*playv1.WeaponChoice, want ...string) {
	t.Helper()
	var got []string
	for _, c := range choices {
		if !c.GetEligible() {
			continue
		}
		got = append(got, c.GetKey())
		if c.GetNamePt() == "" {
			t.Errorf("%s: %s has no name", what, c.GetKey())
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s: eligible weapons %v, want %v (all: %v)", what, got, want, choices)
	}
}

func wantNoChoices(t *testing.T, what string, choices []*playv1.WeaponChoice) {
	t.Helper()
	if len(choices) != 0 {
		t.Errorf("%s: weapon_choices = %v, want none", what, choices)
	}
}

// spellChoices is the weapons of each target of Magic Weapon, by label, as u reads Pensantus's turn.
func (a *armed) spellChoices(t *testing.T, u *user, e *playv1.Encounter) map[string][]*playv1.WeaponChoice {
	t.Helper()
	st := spellTargetsOf(a.mustOptions(t, u, e, "Pensantus"), magicWeaponKey)
	if st == nil {
		t.Fatalf("no targets of %s in the options", magicWeaponKey)
	}
	out := map[string][]*playv1.WeaponChoice{}
	for _, tg := range st.GetTargets() {
		out[tg.GetLabel()] = tg.GetWeaponChoices()
	}
	if len(out["Toren"]) == 0 {
		t.Fatalf("Toren has no weapon_choices for %s", magicWeaponKey)
	}
	return out
}

func TestMagicWeaponChoicesInACombat(t *testing.T) {
	t.Parallel()
	a, guard := newSentryParty(t)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: guard.GetId()}}, npcRolls: []int{1},
		players: map[string]int32{"Pensantus": 20, "Toren": 15, "Brisa": 10}, reveal: []string{sentry},
		at: map[string][2]int32{"Pensantus": {5, 5}, "Toren": {6, 5}, "Brisa": {12, 3}, sentry: {4, 4}},
	})
	master := a.spellChoices(t, a.master, e)
	wantEligible(t, "the master, Toren", master["Toren"], shortbowKey)
	wantEligible(t, "the master, the NPC", master[sentry], rapier)
	player := a.spellChoices(t, a.ana, e)
	wantEligible(t, "a player, Toren", player["Toren"], shortbowKey)
	wantNoChoices(t, "a player, the NPC", player[sentry])
	wantNoChoices(t, "a player, a character out of reach", player["Brisa"])
}

// castTargets is the targets of an outside cast of Pensantus, as u reads them.
func (a *armed) castTargets(t *testing.T, u *user) []*playv1.CastingTarget {
	t.Helper()
	res, err := u.casting.GetCastOptions(t.Context(), connect.NewRequest(&playv1.GetCastOptionsRequest{CampaignId: a.campaignID, CharacterId: a.pens.GetId()}))
	if err != nil {
		t.Fatalf("GetCastOptions() error = %v", err)
	}
	return res.Msg.GetTargets()
}

func choicesOf(targets []*playv1.CastingTarget, id string) []*playv1.WeaponChoice {
	for _, tg := range targets {
		if tg.GetCharacterId() == id {
			return tg.GetWeaponChoices()
		}
	}
	return nil
}

func TestMagicWeaponChoicesOutsideACombat(t *testing.T) {
	t.Parallel()
	a, guard := newSentryParty(t)
	master, player := a.castTargets(t, a.master), a.castTargets(t, a.ana)
	if len(choicesOf(master, a.toren.GetId())) == 0 {
		t.Fatalf("Toren has no weapon_choices for %s", magicWeaponKey)
	}
	wantEligible(t, "the master, Toren", choicesOf(master, a.toren.GetId()), shortbowKey)
	wantEligible(t, "the master, the NPC", choicesOf(master, guard.GetId()), rapier)
	wantEligible(t, "a player, Toren", choicesOf(player, a.toren.GetId()), shortbowKey)
	wantEligible(t, "a player, Brisa", choicesOf(player, a.bri.GetId()), rapier)
	for _, tg := range player {
		if tg.GetNpc() {
			wantNoChoices(t, "a player, the NPC "+tg.GetName(), tg.GetWeaponChoices())
		}
	}
}
