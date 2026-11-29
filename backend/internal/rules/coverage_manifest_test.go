package rules

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The rule-coverage manifest: the row files under srd51/coverage say what the app does with
// each entry of the SRD snapshot (docs/rules-content.md#the-rule-coverage-manifest).

const (
	coverageDir   = "srd51/coverage"
	snapshotDir   = "srd51/data"
	productRules  = "docs/product/rules.md"
	moduleRootRel = "../.."
	repoRootRel   = "../../.."
)

// coveredSnapshotFiles are the ten snapshot files whose keys all need a row.
var coveredSnapshotFiles = []string{
	"backgrounds", "equipment", "feats", "features", "languages",
	"magic-items", "skills", "spells", "traits", "weapon-properties",
}

// coverageStatus is what a status requires and allows besides.
type coverageStatus struct {
	required []string
	allowed  []string
}

var coverageStatuses = map[string]coverageStatus{
	"runs":      {required: []string{"proof"}, allowed: []string{"issue"}},
	"part":      {required: []string{"issue"}, allowed: []string{"proof"}},
	"said":      {allowed: []string{"issue"}},
	"silent":    {required: []string{"issue"}},
	"wrong":     {required: []string{"issue"}, allowed: []string{"proof"}},
	"by-design": {required: []string{"rule"}},
	"no-effect": {},
	"claimed":   {},
	"unjudged":  {},
}

// coveragePrefixes are the key prefixes each row file allows.
var coveragePrefixes = map[string][]string{
	"features.tsv":          {"feature"},
	"traits.tsv":            {"trait"},
	"backgrounds.tsv":       {"background", "background-feature"},
	"feats.tsv":             {"feat"},
	"languages.tsv":         {"language"},
	"proficiency-kinds.tsv": {"proficiency-kind"},
	"skills.tsv":            {"skill"},
	"equipment.tsv":         {"equipment", "gear", "weapon-property", "weapon-special"},
	"magic-items.tsv":       {"item"},
	"rules.tsv":             {"rule"},
	"monster-kinds.tsv": {
		"monster-ac", "monster-action", "monster-action-usage", "monster-condition_immunities",
		"monster-immunities", "monster-legendary", "monster-reaction", "monster-resistances",
		"monster-sense", "monster-speed", "monster-trait", "monster-usage", "monster-vulnerabilities",
	},
}

var (
	spellFileRe   = regexp.MustCompile(`^spells-([0-9])\.tsv$`)
	testNameRe    = regexp.MustCompile(`^Test[A-Za-z0-9_]*$`)
	ruleIDRe      = regexp.MustCompile(`^RN-[0-9]+$`)
	testDeclRe    = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]*)\(`)
	ruleHeadingRe = regexp.MustCompile(`(?m)^## (RN-[0-9]+):`)
)

// coverageRow is one parsed line of a row file.
type coverageRow struct {
	file   string
	line   int
	key    string
	status string
	fields map[string][]string
}

// where names the row for a message.
func (r coverageRow) where() string {
	return fmt.Sprintf("%s:%d %s", r.file, r.line, r.key)
}

// coverageSnapshot holds the keys of the covered snapshot files.
type coverageSnapshot struct {
	keys        map[string]bool
	spellLevels map[string]int
	prefixes    map[string]bool
}

// manifestProblems collects every problem found, to report them all.
type manifestProblems []string

func (p *manifestProblems) add(format string, args ...any) {
	*p = append(*p, fmt.Sprintf(format, args...))
}

func TestRuleCoverageManifest(t *testing.T) {
	t.Parallel()
	snap, err := readCoverageSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	files, err := coverageFileNames()
	if err != nil {
		t.Fatal(err)
	}
	var problems manifestProblems
	var rows []coverageRow
	for _, name := range files {
		parsed, errs := readCoverageFile(name)
		problems = append(problems, errs...)
		rows = append(rows, parsed...)
	}
	known, err := knownTestNames()
	if err != nil {
		t.Fatal(err)
	}
	rules, err := knownRuleIDs()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		problems = append(problems, checkRowFields(r, known, rules)...)
		problems = append(problems, checkRowKey(r, snap)...)
	}
	problems = append(problems, checkCoverage(rows, snap)...)
	if len(rows) == 0 {
		problems.add("no row found under %s", coverageDir)
	}
	for _, p := range problems {
		t.Error(p)
	}
}

// readCoverageSnapshot reads the keys of the ten covered snapshot files from disk.
func readCoverageSnapshot() (coverageSnapshot, error) {
	snap := coverageSnapshot{keys: map[string]bool{}, spellLevels: map[string]int{}, prefixes: map[string]bool{}}
	for _, name := range coveredSnapshotFiles {
		raw, err := os.ReadFile(filepath.Join(snapshotDir, name+".json"))
		if err != nil {
			return snap, err
		}
		var entries []struct {
			Key   string `json:"key"`
			Level int    `json:"level"`
		}
		if err := json.Unmarshal(raw, &entries); err != nil {
			return snap, fmt.Errorf("%s.json: %w", name, err)
		}
		for _, e := range entries {
			snap.keys[e.Key] = true
			snap.prefixes[keyPrefix(e.Key)] = true
			if name == "spells" {
				snap.spellLevels[e.Key] = e.Level
			}
		}
	}
	return snap, nil
}

// keyPrefix is the part of a key before its first colon.
func keyPrefix(key string) string {
	prefix, _, _ := strings.Cut(key, ":")
	return prefix
}

// coverageFileNames lists the row files, sorted.
func coverageFileNames() ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(coverageDir, "*.tsv"))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(paths))
	for _, p := range paths {
		names = append(names, filepath.Base(p))
	}
	sort.Strings(names)
	return names, nil
}

// readCoverageFile parses one row file and reports its format problems.
func readCoverageFile(name string) ([]coverageRow, manifestProblems) {
	var problems manifestProblems
	raw, err := os.ReadFile(filepath.Join(coverageDir, name))
	if err != nil {
		problems.add("%s: %v", name, err)
		return nil, problems
	}
	text := string(raw)
	if text != "" && !strings.HasSuffix(text, "\n") {
		problems.add("%s: the last line does not end with a newline", name)
	}
	var rows []coverageRow
	prev := ""
	for i, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		if text == "" {
			break
		}
		row, err := parseCoverageLine(name, i+1, line)
		if err != nil {
			problems.add("%s:%d: %v", name, i+1, err)
			continue
		}
		if prev != "" && row.key < prev {
			problems.add("%s: not sorted by key in byte order (%s after %s)", row.where(), row.key, prev)
		}
		prev = row.key
		rows = append(rows, row)
	}
	return rows, problems
}

// parseCoverageLine splits a line into key, status and name=value fields.
func parseCoverageLine(file string, n int, line string) (coverageRow, error) {
	row := coverageRow{file: file, line: n, fields: map[string][]string{}}
	if strings.ContainsRune(line, '\r') {
		return row, errors.New("malformed line: carriage return")
	}
	parts := strings.Split(line, "\t")
	if len(parts) < 2 || parts[0] == "" {
		return row, fmt.Errorf("malformed line: want key, TAB, status, got %q", line)
	}
	row.key, row.status = parts[0], parts[1]
	if _, ok := coverageStatuses[row.status]; !ok {
		return row, fmt.Errorf("%s: unknown status %q", row.key, row.status)
	}
	for _, f := range parts[2:] {
		name, value, ok := strings.Cut(f, "=")
		if !ok || name == "" || value == "" {
			return row, fmt.Errorf("%s: malformed field %q, want name=value", row.key, f)
		}
		if _, dup := row.fields[name]; dup {
			return row, fmt.Errorf("%s: field %s twice", row.key, name)
		}
		row.fields[name] = strings.Split(value, ",")
	}
	return row, nil
}

// knownTestNames returns the names of the top-level tests declared under backend/.
func knownTestNames() (map[string]bool, error) {
	root, err := os.OpenRoot(moduleRootRel)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	names := map[string]bool{}
	err = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != "." && strings.HasPrefix(d.Name(), ".") {
			return fs.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, err := fs.ReadFile(root.FS(), path)
		if err != nil {
			return err
		}
		for _, m := range testDeclRe.FindAllStringSubmatch(string(raw), -1) {
			names[m[1]] = true
		}
		return nil
	})
	return names, err
}

// knownRuleIDs returns the ids that have a heading in the product rules.
func knownRuleIDs() (map[string]bool, error) {
	raw, err := os.ReadFile(filepath.Join(repoRootRel, filepath.FromSlash(productRules)))
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, m := range ruleHeadingRe.FindAllStringSubmatch(string(raw), -1) {
		ids[m[1]] = true
	}
	return ids, nil
}

// checkRowFields checks the fields of a row against its status.
func checkRowFields(r coverageRow, tests, rules map[string]bool) manifestProblems {
	var problems manifestProblems
	st := coverageStatuses[r.status]
	for _, name := range st.required {
		if _, ok := r.fields[name]; !ok {
			problems.add("%s: status %s needs %s=", r.where(), r.status, name)
		}
	}
	names := make([]string, 0, len(r.fields))
	for name := range r.fields {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !containsString(st.required, name) && !containsString(st.allowed, name) {
			problems.add("%s: status %s does not allow %s=", r.where(), r.status, name)
			continue
		}
		for _, item := range r.fields[name] {
			if msg := checkFieldItem(name, item, tests, rules); msg != "" {
				problems.add("%s: %s", r.where(), msg)
			}
		}
	}
	return problems
}

// checkFieldItem checks one item of a field value and returns the problem, if any.
func checkFieldItem(name, item string, tests, rules map[string]bool) string {
	switch name {
	case "issue":
		if n, err := strconv.Atoi(item); err != nil || n <= 0 || strconv.Itoa(n) != item {
			return fmt.Sprintf("issue %q is not a positive integer", item)
		}
	case "rule":
		if !ruleIDRe.MatchString(item) {
			return fmt.Sprintf("rule %q is not an RN id", item)
		}
		if !rules[item] {
			return fmt.Sprintf("rule %s has no heading in %s", item, productRules)
		}
	case "proof":
		if !testNameRe.MatchString(item) {
			return fmt.Sprintf("proof %q is not a test name", item)
		}
		if !tests[item] {
			return fmt.Sprintf("proof %s is declared by no _test.go file as func %s(", item, item)
		}
	}
	return ""
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// checkRowKey checks that a row's key belongs in its file and, when its prefix is in the
// snapshot, is a snapshot key.
func checkRowKey(r coverageRow, snap coverageSnapshot) manifestProblems {
	var problems manifestProblems
	prefix := keyPrefix(r.key)
	if !containsString(allowedPrefixes(r.file), prefix) {
		problems.add("%s: prefix %s is not allowed in %s", r.where(), prefix, r.file)
		return problems
	}
	if !snap.prefixes[prefix] {
		return problems
	}
	if !snap.keys[r.key] && !nestedFeatKey(r, snap) {
		problems.add("%s: not a key of the snapshot", r.where())
	}
	if level, ok := snap.spellLevels[r.key]; ok {
		if m := spellFileRe.FindStringSubmatch(r.file); len(m) < 2 || m[1] != strconv.Itoa(level) {
			problems.add("%s: a level %d spell is in %s", r.where(), level, r.file)
		}
	}
	return problems
}

// allowedPrefixes returns the prefixes a file allows.
func allowedPrefixes(file string) []string {
	if spellFileRe.MatchString(file) {
		return []string{"spell"}
	}
	return coveragePrefixes[file]
}

// nestedFeatKey reports whether the row is a feat:<key>:<part> key in feats.tsv of a snapshot feat.
func nestedFeatKey(r coverageRow, snap coverageSnapshot) bool {
	if r.file != "feats.tsv" || keyPrefix(r.key) != "feat" {
		return false
	}
	i := strings.LastIndex(r.key, ":")
	return strings.Count(r.key, ":") >= 2 && i < len(r.key)-1 && snap.keys[r.key[:i]]
}

// checkCoverage checks that every snapshot key has exactly one row, across all files.
func checkCoverage(rows []coverageRow, snap coverageSnapshot) manifestProblems {
	var problems manifestProblems
	seen := map[string]coverageRow{}
	for _, r := range rows {
		if first, dup := seen[r.key]; dup {
			problems.add("%s: key already has a row at %s:%d", r.where(), first.file, first.line)
			continue
		}
		seen[r.key] = r
	}
	missing := make([]string, 0)
	for key := range snap.keys {
		if _, ok := seen[key]; !ok {
			missing = append(missing, key)
		}
	}
	sort.Strings(missing)
	for _, key := range missing {
		problems.add("%s: snapshot key has no row", key)
	}
	return problems
}
