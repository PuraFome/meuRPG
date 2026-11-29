package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func runMain(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var o, e bytes.Buffer
	code = realMain(args, &o, &e)
	return code, o.String(), e.String()
}

func writeRows(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRuleCoverageTotals(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeRows(t, dir, "a.tsv", "skill:a\tclaimed\nskill:b\twrong\tissue=1\nskill:c\tclaimed\n")
	writeRows(t, dir, "b.tsv", "spell:a\tsilent\tissue=2\n")
	code, stdout, stderr := runMain(t, "-dir", dir)
	want := "claimed    2\nsilent     1\nwrong      1\ntotal      4\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want stdout %q", code, stdout, stderr, want)
	}
}

func TestRuleCoverageRefusals(t *testing.T) {
	t.Parallel()
	empty := t.TempDir()
	bad := t.TempDir()
	writeRows(t, bad, "x.tsv", "skill:a\n")
	for _, args := range [][]string{{"-dir", empty}, {"-dir", bad}, {"-nope"}} {
		if code, _, _ := runMain(t, args...); code != exitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, exitUsage)
		}
	}
}
