package scenariotest

import (
	"strings"
	"testing"
)

const rulesDir = "../../rules"

func TestParseSingleAndCases(t *testing.T) {
	t.Parallel()
	single := `{"row":"feature:x","rule":"r","setup":{"race":"race:elf","choices":{"features":["a"],"languages":{"o":["l"]}}},
	 "contrast":{"setup":{"race":null,"choices":{"features":null}},"why":"w"},
	 "expect":[{"read":"speed","kind":"walk","delta":10},{"read":"language","key":"k","gained":true}],"unread":["u"],"notes":"n"}`
	f, err := Parse("feature-x", []byte(single))
	if err != nil {
		t.Fatal(err)
	}
	s := f.Scenarios[0]
	if f.Row != "feature:x" || len(f.Scenarios) != 1 || s.Name != "feature-x" {
		t.Fatalf("unexpected file %+v", f)
	}
	if s.Setup.Race != "race:elf" || s.Contrast.Race != "" {
		t.Errorf("race: case %q contrast %q", s.Setup.Race, s.Contrast.Race)
	}
	if len(s.Setup.Choices.Features) != 1 || len(s.Contrast.Choices.Features) != 0 || len(s.Contrast.Choices.Languages) != 1 {
		t.Errorf("choices merge: %+v / %+v", s.Setup.Choices, s.Contrast.Choices)
	}
	if s.Expect[0].ModeName() != "delta" || *s.Expect[0].Delta != 10 || s.Expect[1].ModeName() != "gained" {
		t.Errorf("expects: %+v", s.Expect)
	}
	cases := `{"row":"feature:y","cases":[{"setup":{"race":"a"},"contrast":{"setup":{},"same":true}},
	 {"setup":{"race":"b"},"contrast":{"setup":{"race":"c"}},"expect":[{"read":"x","value":""}]}]}`
	f, err = Parse("feature-y", []byte(cases))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Scenarios) != 2 || f.Scenarios[1].Name != "feature-y/case-2" || !f.Scenarios[0].Same || f.Scenarios[1].Contrast.Race != "c" {
		t.Errorf("cases: %+v", f.Scenarios)
	}
}

func TestParseRefusals(t *testing.T) {
	t.Parallel()
	const head = `{"row":"r","setup":{"race":"a"},`
	bad := map[string]string{
		"unknown setup field":    head + `"contrast":{"setup":{}},"expect":[{"read":"x","delta":1}],"typo":1}`,
		"unknown setup key":      `{"row":"r","setup":{"racce":"a"},"contrast":{"setup":{}},"expect":[{"read":"x","delta":1}]}`,
		"unknown contrast key":   head + `"contrast":{"setup":{"racce":"a"}},"expect":[{"read":"x","delta":1}]}`,
		"unknown expect field":   head + `"contrast":{"setup":{}},"expect":[{"read":"x","delta":1,"selector":"a"}]}`,
		"two modes":              head + `"contrast":{"setup":{}},"expect":[{"read":"x","delta":1,"gained":true}]}`,
		"no mode":                head + `"contrast":{"setup":{}},"expect":[{"read":"x"}]}`,
		"false gained":           head + `"contrast":{"setup":{}},"expect":[{"read":"x","gained":false}]}`,
		"no expect, not same":    head + `"contrast":{"setup":{}}}`,
		"same with expect":       head + `"contrast":{"setup":{},"same":true},"expect":[{"read":"x","delta":1}]}`,
		"no row":                 `{"setup":{},"contrast":{"setup":{}},"expect":[{"read":"x","delta":1}]}`,
		"cases and own scenario": `{"row":"r","setup":{},"cases":[{"setup":{},"contrast":{"setup":{},"same":true}}]}`,
	}
	for name, src := range bad {
		if _, err := Parse("f", []byte(src)); err == nil {
			t.Errorf("%s: parsed without error", name)
		}
	}
}

func TestMergeDoesNotChangeItsArguments(t *testing.T) {
	t.Parallel()
	setup := map[string]any{"race": "a", "choices": map[string]any{"features": []any{"f"}, "cantrips": []any{"c"}}}
	contrast := map[string]any{"race": nil, "choices": map[string]any{"features": nil}}
	got := Merge(setup, contrast)
	if _, ok := got["race"]; ok {
		t.Error("null did not remove race")
	}
	ch := got["choices"].(map[string]any)
	if _, ok := ch["features"]; ok || ch["cantrips"] == nil {
		t.Errorf("choices merge: %v", ch)
	}
	if setup["race"] != "a" || len(setup["choices"].(map[string]any)) != 2 {
		t.Errorf("setup changed: %v", setup)
	}
}

func TestSheetFilesParse(t *testing.T) {
	t.Parallel()
	files, err := Load(rulesDir + "/testdata/scenarios/sheet")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if len(f.Scenarios) == 0 {
			t.Errorf("%s: no scenario", f.Name)
		}
	}
}

// TestScenariosTieToManifest checks that every scenario names a row of the manifest, and that every row
// that runs with the sheet runner as its proof has a scenario file.
func TestScenariosTieToManifest(t *testing.T) {
	t.Parallel()
	files, err := Load(rulesDir + "/testdata/scenarios/sheet")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ReadManifest(rulesDir + "/srd51/coverage")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range Problems(files, rows, "TestSheetScenarios") {
		t.Error(p)
	}
}

func TestProblemsFindsBothGaps(t *testing.T) {
	t.Parallel()
	files := []File{{Name: "a", Row: "feature:a"}, {Name: "b", Row: "feature:nope"}}
	rows := []ManifestRow{
		{Key: "feature:a", Status: "runs", Proof: []string{"TestSheetScenarios"}},
		{Key: "feature:c", Status: "runs", Proof: []string{"TestOther", "TestSheetScenarios"}},
		{Key: "feature:d", Status: "claimed"},
		{Key: "feature:e", Status: "runs", Proof: []string{"TestOther"}},
	}
	got := strings.Join(Problems(files, rows, "TestSheetScenarios"), "\n")
	if !strings.Contains(got, "feature:nope is no row") || !strings.Contains(got, "feature:c is runs") || strings.Count(got, "\n") != 1 {
		t.Errorf("problems: %q", got)
	}
}
