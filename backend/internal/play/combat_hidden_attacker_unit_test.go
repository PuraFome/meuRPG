package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/sight"
)

// The attack of a creature the master hid (RN-34), read as the screen reads it. These need no database.

const (
	hiddenKind = playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_HIDDEN_BY_MASTER
	askNormal  = playv1.RollMode_ROLL_MODE_NORMAL
	askAdv     = playv1.RollMode_ROLL_MODE_ADVANTAGE
	askDisadv  = playv1.RollMode_ROLL_MODE_DISADVANTAGE
	askNothing = playv1.RollMode_ROLL_MODE_UNSPECIFIED
)

// ambushScene is a hidden goblin at (5,5), Toren east of it and Brisa three squares east.
type ambushScene struct {
	attacker, toren, brisa playdb.Combatant
	facts                  modeFacts
	viewer                 combatViewer
	ranged                 bool
}

func newAmbushScene() ambushScene {
	goblin := spaceFighter("goblin", "medium", 5, 5)
	goblin.Kind, goblin.Side, goblin.Label, goblin.Hidden = kindNPC, "enemy", "Goblin 2", true
	toren := spaceFighter("toren", "medium", 6, 5)
	toren.Side, toren.Label = "party", "Toren"
	brisa := spaceFighter("brisa", "medium", 8, 5)
	brisa.Side, brisa.Label = "party", "Brisa"
	return ambushScene{attacker: goblin, toren: toren, brisa: brisa, viewer: combatViewer{master: true}}
}

// read is the target as the options list it.
func (s ambushScene) read(target playdb.Combatant) *playv1.TargetInReach {
	attack := link.Attack{Key: "atk", Melee: !s.ranged, Weapon: true, RangeFt: meleeReachFt}
	if s.ranged {
		attack.RangeFt, attack.LongRangeFt = 80, 320
	}
	facts := s.facts
	facts.cs = []playdb.Combatant{s.attacker, s.toren, s.brisa}
	if target.ID != s.toren.ID && target.ID != s.brisa.ID {
		facts.cs = append(facts.cs, target)
	}
	modes := turnModes{
		who: s.attacker, sheet: link.Sheet{Attacks: []link.Attack{attack}}, facts: facts, viewer: s.viewer,
		names: func(k string) string { return k },
		pairs: sight.NewBook(func(playdb.Combatant) (sight.Pair, error) { return sight.Pair{}, nil }),
	}
	tg := &playv1.TargetInReach{CombatantId: target.ID}
	modes.annotate("atk", []*playv1.TargetInReach{tg})
	return tg
}

// wantProposal checks the mode, the mode without the mark and the kinds of the sources, in order.
func wantProposal(t *testing.T, tg *playv1.TargetInReach, mode, without playv1.RollMode, kinds ...playv1.AdvantageSourceKind) {
	t.Helper()
	var got []playv1.AdvantageSourceKind
	for _, src := range tg.GetSources() {
		got = append(got, src.GetKind())
	}
	ok := tg.GetRollMode() == mode && tg.GetModeWithoutMark() == without && len(got) == len(kinds)
	for i := 0; ok && i < len(kinds); i++ {
		ok = got[i] == kinds[i]
	}
	if !ok {
		t.Errorf("mode %v, without the mark %v, sources %v; want %v, %v, %v", tg.GetRollMode(), tg.GetModeWithoutMark(), got, mode, without, kinds)
	}
}

// A player's character, with a player or without one, and a player's creature: advantage, one reason.
func TestAHiddenAttackerHasAdvantageAgainstAPlayersCombatant(t *testing.T) {
	t.Parallel()
	owner := "caio"
	for name, edit := range map[string]func(*playdb.Combatant){
		"a character with no player": func(*playdb.Combatant) {},
		"a character":                func(c *playdb.Combatant) { c.UserID = &owner },
		"a player's creature":        func(c *playdb.Combatant) { c.Kind = kindCreature },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newAmbushScene()
			edit(&s.toren)
			tg := s.read(s.toren)
			wantProposal(t, tg, askAdv, askNormal, hiddenKind)
			if len(tg.GetSources()) == 1 {
				if got, want := tg.GetSources()[0].GetTextPt(), "Toren não vê o Goblin 2, que você escondeu"; got != want {
					t.Errorf("sentence = %q, want %q", got, want)
				}
			}
		})
	}
}

// The article of the sentence follows the attacker's name.
func TestTheReasonOfAHiddenAttackerTakesTheArticleOfItsName(t *testing.T) {
	t.Parallel()
	s := newAmbushScene()
	s.attacker.Label = "Aranha-lobo 1"
	tg := s.read(s.toren)
	if len(tg.GetSources()) != 1 || tg.GetSources()[0].GetTextPt() != "Toren não vê a Aranha-lobo 1, que você escondeu" {
		t.Errorf("sources = %v", tg.GetSources())
	}
}

// What already decides the roll stays: a monster as the target, an invisible attacker and a hider keep their own.
func TestTheMastersMarkAddsNoSecondSource(t *testing.T) {
	t.Parallel()
	t.Run("a monster attacked by a hidden monster", func(t *testing.T) {
		t.Parallel()
		s := newAmbushScene()
		other := spaceFighter("other", "medium", 5, 6)
		other.Kind, other.Side, other.Label = kindNPC, "enemy", "Goblin 1"
		wantProposal(t, s.read(other), askNormal, askNothing)
	})
	t.Run("invisible", func(t *testing.T) {
		t.Parallel()
		s := newAmbushScene()
		s.attacker.Conditions = []string{"condition:invisible"}
		wantProposal(t, s.read(s.toren), askAdv, askNothing, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_INVISIBLE_ATTACKER)
	})
	t.Run("hiding from the target", func(t *testing.T) {
		t.Parallel()
		s := newAmbushScene()
		s.facts.hiding = []playdb.CombatHiding{{HiderID: "goblin", ObserverID: "toren"}}
		wantProposal(t, s.read(s.toren), askAdv, askNothing, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_UNSEEN_ATTACKER)
	})
}

// The Dodge does not hold against the mark, and a prone target beside the attacker leaves the mark nothing to change.
func TestTheModeWithoutTheMark(t *testing.T) {
	t.Parallel()
	t.Run("a Dodging target", func(t *testing.T) {
		t.Parallel()
		s := newAmbushScene()
		s.facts.states = map[string][]playdb.CombatantState{"toren": {{CombatantID: "toren", Kind: stateDodging}}}
		wantProposal(t, s.read(s.toren), askAdv, askDisadv, hiddenKind)
	})
	t.Run("a prone target", func(t *testing.T) {
		t.Parallel()
		s := newAmbushScene()
		s.toren.Conditions = []string{"condition:prone"}
		wantProposal(t, s.read(s.toren), askAdv, askNothing, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_PRONE_TARGET, hiddenKind)
	})
}

// A hidden shooter beside an enemy that does not see it has no disadvantage for that enemy, whoever it shoots at.
func TestAHiddenShooterBesideAnEnemy(t *testing.T) {
	t.Parallel()
	s := newAmbushScene()
	s.ranged = true
	wantProposal(t, s.read(s.brisa), askAdv, askDisadv, hiddenKind)
	other := spaceFighter("other", "medium", 10, 5)
	other.Kind, other.Side, other.Label = kindNPC, "enemy", "Goblin 1"
	wantProposal(t, s.read(other), askNormal, askDisadv)
}

// Only the master reads the reason and the mode without the mark.
func TestOnlyTheMasterReadsTheModeWithoutTheMark(t *testing.T) {
	t.Parallel()
	s := newAmbushScene()
	s.viewer = combatViewer{userID: "ana"}
	tg := s.read(s.toren)
	if tg.GetModeWithoutMark() != askNothing {
		t.Errorf("a player reads mode_without_mark = %v", tg.GetModeWithoutMark())
	}
	for _, src := range tg.GetSources() {
		if src.GetKind() == hiddenKind {
			t.Errorf("a player reads the source %v", src)
		}
	}
}
