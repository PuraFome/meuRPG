package archtest

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
)

// A row of spell_zones with ended_at set is an area that is gone for everybody: it stays only for the master's undo of
// the end of its concentration. So every read and write of the live areas says `ended_at IS NULL` in its own SQL.

// endedZoneQueries are the queries of spell_zones that do not, each because of what it is for.
var endedZoneQueries = map[string]string{
	"InsertSpellZone":           "puts a new area, which is live",
	"DeleteSpellZone":           "takes one away by the id of a live area the caller has just read",
	"DeleteSpellZonesOfCast":    "the undo of the cast takes its area away, ended or not",
	"RestoreConcentrationZones": "the undo of an end: it reads the ended ones",
}

const liveZonesFilter = "ended_at IS NULL"

func TestEveryQueryOfTheLiveSpellZonesLeavesOutTheEndedOnes(t *testing.T) {
	src, err := os.ReadFile(backendRoot + "/internal/play/queries_zones.sql")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, query := range strings.Split(string(src), "-- name: ")[1:] {
		name, body, _ := strings.Cut(query, " ")
		seen[name] = true
		if endedZoneQueries[name] == "" && !strings.Contains(body, liveZonesFilter) {
			t.Errorf("%s of queries_zones.sql does not say %q: an ended area is read and changed by nobody (or name it in endedZoneQueries, with why)", name, liveZonesFilter)
		}
	}
	for name := range endedZoneQueries {
		if !seen[name] {
			t.Errorf("endedZoneQueries names %s, which queries_zones.sql no longer has", name)
		}
	}
}

// The SQL written by hand (mapseam.go) and the queries of the other files are held to the same.
func TestNoOtherSQLReadsSpellZonesWithTheEndedOnes(t *testing.T) {
	fsys := os.DirFS(backendRoot + "/internal")
	var readers []string
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !mayHoldSQL(path) {
			return err
		}
		src, err := fs.ReadFile(fsys, path)
		if err != nil || !touchesSpellZones(string(src)) {
			return err
		}
		readers = append(readers, d.Name())
		if !strings.Contains(string(src), liveZonesFilter) {
			t.Errorf("%s has SQL on spell_zones and never says %q", path, liveZonesFilter)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(readers, "mapseam.go") {
		t.Errorf("the SQL of mapseam.go on spell_zones was not found (found %v): the test proves nothing", readers)
	}
}

// mayHoldSQL says whether the file is one to look into: the SQL and the Go written by hand, save the file of the queries of
// spell_zones (the test above reads it) and the migrations.
func mayHoldSQL(path string) bool {
	if strings.Contains(path, "migrations") || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, ".sql.go") {
		return false
	}
	return strings.HasSuffix(path, ".go") || strings.HasSuffix(path, ".sql") && !strings.HasSuffix(path, "queries_zones.sql")
}

func touchesSpellZones(src string) bool {
	return slices.ContainsFunc([]string{"FROM spell_zones", "JOIN spell_zones", "UPDATE spell_zones"}, func(verb string) bool {
		return strings.Contains(src, verb)
	})
}
