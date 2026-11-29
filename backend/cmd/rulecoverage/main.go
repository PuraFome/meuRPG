// Command rulecoverage prints how many rows of the rule-coverage manifest each status holds
// (docs/rules-content.md#the-rule-coverage-manifest), and the total.
//
//	rulecoverage [-dir DIRECTORY]
//
// DIRECTORY holds the row files (*.tsv); it defaults to internal/rules/srd51/coverage, which is
// right when the working directory is backend/. The command reads only the status column of
// each row; the test TestRuleCoverageManifest checks the rows.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// exitUsage is the exit code of a refusal: bad flags, a directory that cannot be read.
const exitUsage = 2

// defaultDir is the row directory relative to backend/.
const defaultDir = "internal/rules/srd51/coverage"

func main() {
	os.Exit(realMain(os.Args[1:], os.Stdout, os.Stderr))
}

// realMain is main with its arguments and streams, and returns the exit code.
func realMain(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("rulecoverage", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", defaultDir, "the directory of the row files")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	totals, err := countStatuses(*dir)
	if err != nil {
		fmt.Fprintln(stderr, "rulecoverage:", err)
		return exitUsage
	}
	printTotals(stdout, totals)
	return 0
}

// countStatuses counts the rows of every *.tsv file of dir by status.
func countStatuses(dir string) (map[string]int, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.tsv"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no *.tsv file in %s", dir)
	}
	totals := map[string]int{}
	for _, p := range paths {
		if err := countFile(p, totals); err != nil {
			return nil, err
		}
	}
	return totals, nil
}

// countFile adds the statuses of the rows of one file to totals.
func countFile(path string, totals map[string]int) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		cols := strings.Split(sc.Text(), "\t")
		if len(cols) < 2 || cols[1] == "" {
			return fmt.Errorf("%s:%d: no status column", path, n)
		}
		totals[cols[1]]++
	}
	return sc.Err()
}

// printTotals writes one line per status, by name, then the overall total.
func printTotals(w io.Writer, totals map[string]int) {
	names := make([]string, 0, len(totals))
	sum := 0
	for name, n := range totals {
		names = append(names, name)
		sum += n
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(w, "%-10s %d\n", name, totals[name])
	}
	fmt.Fprintf(w, "%-10s %d\n", "total", sum)
}
