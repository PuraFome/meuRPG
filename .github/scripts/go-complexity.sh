#!/usr/bin/env bash
# No hand-written Go function of backend/ may pass the complexity limits.
# Measures every hand-written Go file and fails on any function over a limit,
# naming each one with its file and line.
#
#   go-complexity.sh           check every function (CI runs this)
#   go-complexity.sh --lower   the same check, then write the test baseline down
#
# The limits are those of backend/.golangci.yml:
#   cyclomatic       gocyclo v0.6.0: complexity above 15 fails
#   cognitive        gocognit v1.2.0: complexity above 15 fails
#   maintainability  golangci-lint v2.14.0's maintidx: index below 20 fails
#
# Why it exists: golangci-lint's ratchet judges only the lines a change
# touches, and these linters report on the `func` line, so a change to the
# body of an old function never trips them. This script judges every body.
# gocyclo and gocognit run outside golangci-lint, so a //nolint does not hide
# a function from them. Generated files (Go's "// Code generated ... DO NOT
# EDIT." line: backend/gen and the sqlc packages) are left out, as
# golangci-lint leaves them out.
#
# Non-test code has no baseline: every limit holds for every function.
# Tests (hand-written _test.go files) are judged by gocyclo and gocognit only,
# and golangci-lint leaves them out of both. The old offenders are listed in
# .github/go-test-complexity, one line per function over 15 on either score:
# package dir (relative to backend/), package name, function as gocyclo prints
# it, gocyclo score, gocognit score. The key is dir + package + function, never
# a file or line, so moving a function within its package or changing its
# parameters keeps its entry. A test function over 15 fails when it is not
# listed, and a listed one fails when either score rises above its recorded
# score.
# maintidx does not judge tests.
#
# --lower writes the baseline down: each score becomes min(recorded, current),
# and an entry whose function is gone or is now within 15 on both scores is
# dropped. It never raises a score and never adds an entry, and any failure
# still fails after the write. Without --lower, a baseline that could be lower
# (an entry gone, lower or within 15) fails, naming each entry, so the change
# that improves a function also records it. The baseline may not grow either:
# against its copy at the merge base with origin/main, an added key or a
# raised score fails (a notice says when there is no such copy to compare).
#
# A //gocyclo:ignore or //gocognit:ignore line in a hand-written file fails:
# no comment hides a function from the limits.
#
# Bash 3.2 compatible (macOS's /bin/bash): no associative arrays, no mapfile.
set -euo pipefail

# The limits: keep them equal to gocyclo.min-complexity and
# gocognit.min-complexity in backend/.golangci.yml. maintidx's (under: 20)
# is read from that file by golangci-lint itself.
cyclo_over=15
cognit_over=15

# Every tool pinned by its module version. golangci-lint v2.14.0 bundles
# gocognit v1.2.1, whose scoring code (gocognit.go) is the same as v1.2.0's. Keep golangci_version equal to the
# Makefile's and the golangci-lint-action's in .github/workflows/backend.yml.
gocyclo_pkg=github.com/fzipp/gocyclo/cmd/gocyclo@v0.6.0
gocognit_pkg=github.com/uudashr/gocognit/cmd/gocognit@v1.2.0
golangci_version=2.14.0

test_baseline=.github/go-test-complexity

mode=check
case "${1:-}" in
  "") ;;
  --lower) mode=lower ;;
  *) echo "usage: go-complexity.sh [--lower]" >&2; exit 2 ;;
esac
if [ $# -gt 1 ]; then
  echo "usage: go-complexity.sh [--lower]" >&2
  exit 2
fi

repo=$(cd "$(dirname "$0")/../.." && pwd)
baseline="$repo/$test_baseline"
cd "$repo/backend"
[ -f "$baseline" ] || { echo "::error::go-complexity.sh needs $test_baseline" >&2; exit 2; }

command -v jq >/dev/null || { echo "::error::go-complexity.sh needs jq" >&2; exit 2; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# The hand-written, non-test Go files, relative to backend/. grep -L lists
# the files WITHOUT the generated line; its exit status only says whether it
# listed any (and differs between grep versions), so the list is what counts.
find . -name testdata -prune -o -name '*.go' ! -name '*_test.go' -print | sed 's|^\./||' | LC_ALL=C sort > "$tmp/all"
xargs grep -L -E '^// Code generated .* DO NOT EDIT\.$' < "$tmp/all" > "$tmp/files" || true
if [ ! -s "$tmp/files" ]; then
  echo "::error::go-complexity.sh found no hand-written Go file under backend/" >&2
  exit 2
fi
files=()
while IFS= read -r f; do files+=("$f"); done < "$tmp/files"

# The hand-written test files, the same way.
find . -name testdata -prune -o -name '*_test.go' -print | sed 's|^\./||' | LC_ALL=C sort > "$tmp/tall"
xargs grep -L -E '^// Code generated .* DO NOT EDIT\.$' < "$tmp/tall" > "$tmp/tfiles" || true
if [ ! -s "$tmp/tfiles" ]; then
  echo "::error::go-complexity.sh found no hand-written Go test file under backend/" >&2
  exit 2
fi
tfiles=()
while IFS= read -r f; do tfiles+=("$f"); done < "$tmp/tfiles"

# No comment hides a function from the limits: gocyclo and gocognit skip a
# function whose doc comment holds //gocyclo:ignore or //gocognit:ignore, so
# any such line in a hand-written file fails.
# xargs runs grep in batches and exits non-zero when one finds nothing, so the
# list of hits is what counts.
cat "$tmp/files" "$tmp/tfiles" | xargs grep -H -n -E '//[[:space:]]*(gocyclo|gocognit):[[:space:]]*ignore' > "$tmp/ignores" || true
if [ -s "$tmp/ignores" ]; then
  echo "No comment may hide a function from the complexity limits (see docs/ci.md, \"Complexity limits\"):"
  while IFS= read -r hit; do
    file=${hit%%:*}; rest=${hit#*:}; line=${rest%%:*}
    echo "  $file:$line: ${rest#*:}"
    echo "::error file=backend/$file,line=$line::a gocyclo or gocognit ignore directive hides a function from the complexity limits: remove it and split the function"
  done < "$tmp/ignores"
  exit 1
fi

# Without -over, gocyclo and gocognit list every function and exit 0, so a
# non-zero exit is a real failure; the limits are applied below. Each output
# line is "<score> <package> <function> <file:line:column>".
go run "$gocyclo_pkg" "${files[@]}" > "$tmp/gocyclo"
go run "$gocognit_pkg" "${files[@]}" > "$tmp/gocognit"
go run "$gocyclo_pkg" "${tfiles[@]}" > "$tmp/t-gocyclo"
go run "$gocognit_pkg" "${tfiles[@]}" > "$tmp/t-gocognit"

# maintidx only runs inside golangci-lint: its own command is built on a 2021
# golang.org/x/tools that cannot load today's packages. CI's lint step puts
# the pinned binary on PATH; anywhere else without it, `go run` builds it (a
# minute or two the first time, as for `make lint`).
if command -v golangci-lint >/dev/null && golangci-lint version 2>/dev/null | grep -q "version $golangci_version "; then
  golangci=(golangci-lint)
else
  golangci=(go run "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v$golangci_version")
fi
"${golangci[@]}" run --enable-only=maintidx --tests=false --issues-exit-code=0 \
  --max-issues-per-linter=0 --max-same-issues=0 --show-stats=false \
  --output.json.path="$tmp/maintidx.json" ./...

# One line per function over a limit: "<metric>\t<score>\t<function>\t<file:line>".
# maintidx prints the bare name; the receiver comes from the `func` line it
# quotes, written the way gocyclo writes it ("(*Service).Name").
{
  awk -v metric=cyclomatic -v over="$cyclo_over" 'BEGIN { OFS = "\t" }
    $1 > over { f = $3; for (i = 4; i < NF; i++) f = f " " $i; pos = $NF; sub(/:[0-9]+$/, "", pos); print metric, $1, f, pos }' "$tmp/gocyclo"
  awk -v metric=cognitive -v over="$cognit_over" 'BEGIN { OFS = "\t" }
    $1 > over { f = $3; for (i = 4; i < NF; i++) f = f " " $i; pos = $NF; sub(/:[0-9]+$/, "", pos); print metric, $1, f, pos }' "$tmp/gocognit"
  jq -r '.Issues[]? | select(.FromLinter == "maintidx")
    | ((.Text | capture("Function name: (?<name>[^,]+),.* Maintainability Index: (?<mi>-?[0-9]+)"))
       // error("go-complexity.sh cannot read this maintidx message: \(.Text)")) as $m
    | [(.SourceLines[0] // "") | match("^func \\((?:\\w+ )?(\\*?\\w+)") | .captures[0].string] as $recv
    | ["maintainability", $m.mi, ((if ($recv | length) > 0 then "(" + $recv[0] + ")." else "" end) + $m.name), "\(.Pos.Filename):\(.Pos.Line)"]
    | @tsv' "$tmp/maintidx.json"
} > "$tmp/raw"

# The test functions against the baseline. One awk joins the baseline with
# both score lists by key (dir, package, function). A function printed twice
# under one key (two files of a package) counts with its higher score.
# It writes "<file>\t<line>\t<text>" per failure to t-fail, the baseline as it
# would be lowered to t-newbase, and the number of lowerable entries to
# t-lowerable.
: > "$tmp/t-fail"
: > "$tmp/t-newbase"
: > "$tmp/t-stale"
echo 0 > "$tmp/t-lowerable"
awk -v lim="$cyclo_over" -v base="$baseline" -v cycf="$tmp/t-gocyclo" \
  -v failf="$tmp/t-fail" -v basef="$tmp/t-newbase" -v lowf="$tmp/t-lowerable" -v stalef="$tmp/t-stale" '
  function fn(  f, i) { f = $3; for (i = 4; i < NF; i++) f = f " " $i; return f }
  FILENAME == base {
    if ($0 ~ /^#/ || $0 == "") next
    split($0, b, "\t")
    k = b[1] SUBSEP b[2] SUBSEP b[3]
    rc[k] = b[4] + 0; rg[k] = b[5] + 0; inb[k] = 1
    next
  }
  {
    pos = $NF; sub(/:[0-9]+$/, "", pos)
    file = pos; sub(/:[0-9]+$/, "", file)
    dir = file; if (!sub(/\/[^\/]*$/, "", dir)) dir = "."
    k = dir SUBSEP $2 SUBSEP fn()
    seen[k] = 1; where[k] = pos
    if (FILENAME == cycf) {
      if (!(k in cy) || $1 + 0 > cy[k]) { cy[k] = $1 + 0; loc[k] = pos }
    } else if (!(k in cg) || $1 + 0 > cg[k]) { cg[k] = $1 + 0; if (!(k in loc)) loc[k] = pos }
  }
  function mn(a, c) { return a < c ? a : c }
  END {
    nf = 0; lowerable = 0
    for (k in seen) {
      c = cy[k] + 0; g = cg[k] + 0
      split(k, kp, SUBSEP)
      pos = loc[k]; file = pos; sub(/:[0-9]+$/, "", file); ln = pos; sub(/^.*:/, "", ln)
      if (k in inb) {
        if (c > rc[k] || g > rg[k]) {
          print file "\t" ln "\t" "test " kp[3] ": cyclomatic " c ", cognitive " g " are above its recorded cyclomatic " rc[k] ", cognitive " rg[k] " (a listed function may not get worse)" > failf
        }
        if (c <= lim && g <= lim) {
          lowerable++
          print kp[1] " " kp[3] ": now within " lim " (cyclomatic " c ", cognitive " g "), its entry goes" > stalef
        } else {
          nc = mn(rc[k], c); ng = mn(rg[k], g)
          if (nc < rc[k] || ng < rg[k]) {
            lowerable++
            print kp[1] " " kp[3] ": recorded cyclomatic " rc[k] ", cognitive " rg[k] ", now " c ", " g > stalef
          }
          print kp[1] "\t" kp[2] "\t" kp[3] "\t" nc "\t" ng > basef
        }
      } else if (c > lim || g > lim) {
        newoff[++nf] = k
        nfile[nf] = file; nln[nf] = ln; nc_[nf] = c; ng_[nf] = g
      }
    }
    for (k in inb) if (!(k in seen)) {
      lowerable++
      split(k, kp, SUBSEP); print kp[1] " " kp[3] ": listed but gone, its entry goes" > stalef
      gone[kp[1] SUBSEP kp[2]] = gone[kp[1] SUBSEP kp[2]] (gone[kp[1] SUBSEP kp[2]] == "" ? "" : ", ") kp[3]
    }
    for (i = 1; i <= nf; i++) {
      split(newoff[i], kp, SUBSEP)
      t = "test " kp[3] ": cyclomatic " nc_[i] ", cognitive " ng_[i] " over the limit " lim " and not in the baseline"
      gk = kp[1] SUBSEP kp[2]
      if (gk in gone) t = t "; " gone[gk] " is listed but gone: if this is it renamed, split it to " lim ", or keep the old name"
      print nfile[i] "\t" nln[i] "\t" t > failf
    }
    print lowerable > lowf
  }' "$baseline" "$tmp/t-gocyclo" "$tmp/t-gocognit"
LC_ALL=C sort -t "$(printf '\t')" -k1,1 -k2,2n "$tmp/t-fail" > "$tmp/t-fail.sorted"
if [ "$mode" = lower ]; then
  { grep -E '^#' "$baseline" || true; LC_ALL=C sort -t "$(printf '\t')" -k1,1 -k2,2 -k3,3 "$tmp/t-newbase"; } > "$tmp/t-baseline"
  cmp -s "$tmp/t-baseline" "$baseline" || cat "$tmp/t-baseline" > "$baseline"
  echo "Wrote $test_baseline: $(grep -vc -E '^#' "$baseline" || true) entries."
fi
lowerable=$(cat "$tmp/t-lowerable")

# The baseline may not grow: against its copy at the merge base with
# origin/main, it may add no key and raise no score. Without that ref or that
# copy (a shallow checkout, or the branch that creates the file), a notice
# says the comparison is skipped.
: > "$tmp/t-grow"
if ! base_rev=$(git -C "$repo" merge-base HEAD origin/main 2>/dev/null); then
  echo "::notice file=$test_baseline::no merge base with origin/main here: $test_baseline is not compared with main's copy."
elif ! git -C "$repo" show "$base_rev:$test_baseline" > "$tmp/t-mainbase" 2>/dev/null; then
  echo "::notice file=$test_baseline::origin/main has no $test_baseline: it is not compared with main's copy."
else
  awk -v mainf="$tmp/t-mainbase" '
    $0 ~ /^#/ || $0 == "" { next }
    { split($0, b, "\t"); k = b[1] SUBSEP b[2] SUBSEP b[3] }
    FILENAME == mainf { mc[k] = b[4] + 0; mg[k] = b[5] + 0; inm[k] = 1; next }
    !(k in inm) { print b[1] " " b[3] ": not in main'"'"'s baseline: a baseline gains no entry, so a new or renamed function must meet the limit"; next }
    b[4] + 0 > mc[k] || b[5] + 0 > mg[k] { print b[1] " " b[3] ": recorded cyclomatic " b[4] ", cognitive " b[5] ", above main'"'"'s " mc[k] ", " mg[k] ": a baseline gains no point" }
  ' "$tmp/t-mainbase" "$baseline" > "$tmp/t-grow"
fi

# The functions over a limit, by metric and file, each with a CI annotation
# on its line.
LC_ALL=C sort -t "$(printf '\t')" -k1,1 -k4,4 "$tmp/raw" > "$tmp/over"
echo "Functions over the complexity limits (cyclomatic > $cyclo_over, cognitive > $cognit_over, maintainability < 20):"
for m in cyclomatic cognitive maintainability; do
  echo "  $m: $(grep -c "^$m	" "$tmp/over" || true) functions over the limit"
done
echo "Test functions failing the baseline: $(grep -c '' "$tmp/t-fail.sorted" || true)"
# An out-of-date baseline fails in check mode, so the change that improves a
# function also records its lower score (--lower has just written it).
stale=0
if [ "$mode" = check ] && [ "$lowerable" -gt 0 ]; then
  stale=1
  echo "$test_baseline is out of date ($lowerable entries): run .github/scripts/go-complexity.sh --lower and commit it."
  LC_ALL=C sort "$tmp/t-stale" | while IFS= read -r line; do
    echo "  $line"
    echo "::error file=$test_baseline::$line: run .github/scripts/go-complexity.sh --lower"
  done
fi
if [ -s "$tmp/t-grow" ]; then
  stale=1
  echo "$test_baseline grew against main's copy:"
  while IFS= read -r line; do
    echo "  $line"
    echo "::error file=$test_baseline::$line"
  done < "$tmp/t-grow"
fi
if [ ! -s "$tmp/over" ] && [ ! -s "$tmp/t-fail.sorted" ]; then
  [ "$stale" = 1 ] && exit 1
  echo "OK: every function is within cyclomatic $cyclo_over, cognitive $cognit_over and maintainability 20 (tests: no worse than $test_baseline)."
  exit 0
fi
echo
echo "Split or simplify these functions (see docs/ci.md, \"Complexity limits\"):"
while IFS=$'\t' read -r metric score fn at; do
  dir=${at%/*}
  [ "$dir" = "$at" ] && dir=.
  echo "  $metric $dir $fn $score ($at)"
  echo "::error file=backend/${at%:*},line=${at##*:}::$metric $score: $fn is over the limit (cyclomatic $cyclo_over, cognitive $cognit_over, maintainability 20)"
done < "$tmp/over"
while IFS=$'\t' read -r file line text; do
  echo "  $text ($file:$line)"
  echo "::error file=backend/$file,line=$line::$text"
done < "$tmp/t-fail.sorted"
exit 1
