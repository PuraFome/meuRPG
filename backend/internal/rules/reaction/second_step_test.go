package reaction

import "testing"

func TestASecondStepAndAReactorWhoCannotAct(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		kind   Kind
		facts  Facts
		closes bool
		keeps  bool
	}{
		{"a rebuke not yet cast closes", HellishRebukeKind, Facts{Incapacitated: true}, true, false},
		{"a rebuke already cast asks its save", HellishRebukeKind, Facts{Incapacitated: true, SecondStep: true}, false, false},
		{"a rebuke already cast still closes with its trigger", HellishRebukeKind, Facts{Incapacitated: true, SecondStep: true, TriggerGone: true}, true, false},
		{"a catch not yet made closes", DeflectKind, Facts{Incapacitated: true}, true, false},
		{"a caught missile is kept", DeflectKind, Facts{Incapacitated: true, SecondStep: true}, true, true},
		{"a throw back still offered stays", DeflectKind, Facts{SecondStep: true}, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, closes := Closure(tc.kind, tc.facts); closes != tc.closes {
				t.Errorf("Closure(%s, %+v) closes = %v, want %v", tc.kind, tc.facts, closes, tc.closes)
			}
			if got := KeepsFirstStep(tc.kind, tc.facts); got != tc.keeps {
				t.Errorf("KeepsFirstStep(%s, %+v) = %v, want %v", tc.kind, tc.facts, got, tc.keeps)
			}
		})
	}
}

// Every reaction with a content key has a name.
func TestEveryNameKeyHasAName(t *testing.T) {
	t.Parallel()
	for kind := range NameKeys {
		if Names[kind] == "" {
			t.Errorf("Names[%s] is empty", kind)
		}
	}
}
