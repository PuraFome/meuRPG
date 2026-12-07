package play

import (
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
)

// The seam of the combat_reaction trial: the one call a test needs that main's API cannot make.
// The fix fills the body of changeCuttingSettings with that call and nothing more.

// cuttingSettings are the bard's play settings for Cutting Words: what the table changes in a running
// combat, as the live session's combat view offers it. A nil field is left as it is.
type cuttingSettings struct {
	// Allies is the switch "também nas jogadas de aliados": whether a roll of a creature of the bard's own
	// side, other than the bard, opens the window too.
	Allies *bool
	// Ask is the "Perguntar" setting: which kinds of roll ask.
	Ask *charactersv1.CuttingWordsAsk
}

// alliesSwitch is cuttingSettings that set only the switch.
func alliesSwitch(on bool) cuttingSettings { return cuttingSettings{Allies: proto.Bool(on)} }

// askSetting is cuttingSettings that set only "Perguntar".
func askSetting(ask charactersv1.CuttingWordsAsk) cuttingSettings { return cuttingSettings{Ask: &ask} }

// changeCuttingSettings has u change the Cutting Words play settings of the bard of a (Brisa, a.bri: its one
// caller, changeBrisa, passes her label, which the call does not need), in the campaign of a, while its combat
// runs and the character's sheet is locked (the session is open).
// It must do what the owning player's and the master's own control of the bard's reactions does, and
// nothing else: the owning player and the master succeed (returning nil), any other user is refused (a
// non-nil error) and changes nothing. The change applies to the next roll that opens a window; a window
// that is already open keeps the settings it opened with.
func changeCuttingSettings(t *testing.T, a *armed, u *user, _ string, s cuttingSettings) error {
	t.Helper()
	_, err := u.characters.SetCuttingWords(t.Context(), connect.NewRequest(&charactersv1.SetCuttingWordsRequest{CampaignId: a.campaignID, CharacterId: a.bri.GetId(), Ask: s.Ask, Allies: s.Allies}))
	return err
}
