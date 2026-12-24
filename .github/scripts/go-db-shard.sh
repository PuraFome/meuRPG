#!/usr/bin/env bash
# Splits the backend's Go tests into the groups the `go-db` CI job runs in
# parallel, each against its own CockroachDB. Run it from backend/.
#
#   go-db-shard.sh <group>        print the group's packages, one per line
#   go-db-shard.sh --run <group>  print the group's `-run` regex (empty unless
#                                 the group is a part of a split package: play
#                                 or leaktest)
#   go-db-shard.sh --check        fail unless the groups together are exactly
#                                 `go list ./...` (nothing skipped, nothing
#                                 twice) and the parts of each split package
#                                 together are exactly that package's tests
#   go-db-shard.sh --check-matrix [workflow...]
#                                 fail unless the `group: [...]` lines of each workflow (backend.yml and nightly-hunt.yml
#                                 by default) name every group exactly once. --check runs it.
#   go-db-shard.sh --verify-scan  fail unless the tests read from each split
#                                 package's source are exactly the tests
#                                 `go test -list` prints (compiles the test
#                                 binaries: about a minute)
#
# The heavy packages are named by hand, from the per-package times of the
# 10/10/2026 run (play 920 s, leaktest 630 s, rules/dungeon 598 s and rules
# 476 s, maps/images 471 s, campaigns 309 s, campaignpackage 253 s, identity
# 157 s, with the groups' packages sharing four vCPUs). The group "rest" is
# everything not named here, so a NEW package lands in "rest" on its own and
# is never skipped. If a group gets too slow, move a package up.
#
# The play package is split by test: play-1 to play-16, each with `-run '^(TestA|TestB)$'`, and the leaktest package the
# same way, in leak-1 to leak-10: every test builds its own world, so no test needs another to run first. The rules
# package (pure, CPU-bound under -race and coverage) is split in rules-1 to rules-3: whole, it reached the 25-minute
# -timeout. The migrations package is split in migrations-1 to migrations-3: every test migrates its own fresh database,
# and whole it neared the -timeout too. A package is split by adding its prefix to split_prefixes, its directory under
# backend/ to split_path, its number of parts to split_parts, and its parts to the split-group patterns of case_packages
# and --run.
#
# Which part a test runs in (assign_parts): the few tests that fill a part by themselves are pinned (pinned_tests), and a
# part with a pin runs nothing else; the slow tests, listed with their seconds in .github/go-test-seconds
# (go-test-seconds.mjs writes it), go one by one, the slowest first, to the part with the least time so far; any other
# test goes to a part by a hash of its name, before them, so a NEW test lands in a part by itself.
# The tests are read from the source, so a group needs no compile to
# get its `-run`; --check proves each test is in
# exactly one part, and --verify-scan that the source reading finds exactly the
# tests `go test -list` prints (Test, Fuzz and Example).
set -euo pipefail

module=github.com/PuraFome/meuRPG/backend

case_packages() {
  case "$1" in
    play-[1-9]|play-[1-9][0-9]|leak-[1-9]|leak-[1-9][0-9]|rules-[1-9]|migrations-[1-9]) echo "$module/$(split_path "${1%-*}")" ;;
    maps) echo "$module/internal/maps" ;;
    characters) echo "$module/internal/characters $module/internal/progression" ;;
    # The CPU-bound pure packages, kept off the runners of the database ones: rules (split
    # above, in rules-1 to rules-3), dungeon with puzzle, and the subpackages of play that hold pure
    # logic (play/advantage, play/damagesteps).
    dungeon) echo "$module/internal/rules/dungeon $module/internal/rules/puzzle $module/internal/play/advantage $module/internal/play/damagesteps" ;;
    rest) echo "" ;;
    *) echo "unknown group: $1" >&2; return 1 ;;
  esac
}

# play-2 to play-16 name the same package as play-1, leak-2 to leak-10 the same as leak-1,
# rules-2 and rules-3 the same as rules-1, and migrations-2 and migrations-3 the same as
# migrations-1: only the first part of a split package counts here.
named_groups="play-1 maps characters rules-1 dungeon leak-1 migrations-1"

# The split packages, by the prefix of their groups (play-N, leak-N, rules-N,
# migrations-N): the directory under backend/ that case_packages names, and the
# number of parts.
split_prefixes="play leak rules migrations"
split_path() {
  case "$1" in
    leak) echo internal/leaktest ;;
    migrations) echo migrations ;;
    *) echo "internal/$1" ;;
  esac
}
split_parts() {
  case "$1" in
    play) echo 16 ;;
    leak) echo 10 ;;
    rules) echo 3 ;;
    migrations) echo 3 ;;
    *) echo "not a split package: $1" >&2; return 1 ;;
  esac
}

all_packages() { go list ./... | sort; }

named_packages() { for g in $named_groups; do case_packages "$g" | tr ' ' '\n'; done | sort; }

# A split package's tests (Test*, Fuzz*, Example*), sorted, one per line, read
# from the top-level `func` lines of its _test.go files (TestMain is not a test).
split_tests() {
  local prefix=$1
  grep -hE '^func (Test|Fuzz|Example)([A-Z0-9_][A-Za-z0-9_]*)?\(' "$(split_path "$prefix")"/*_test.go \
    | sed -E 's/^func ([A-Za-z0-9_]+)\(.*/\1/' | grep -vx TestMain | sort -u
}

# The same list, from `go test -list`, which compiles the test binary and runs no test.
split_tests_compiled() {
  go test -list '.*' "$module/$(split_path "$1")" | grep -E '^(Test|Fuzz|Example)[A-Za-z0-9_]*$' | sort
}

# The tests of a split package that are pinned to a part: "<test> <part>" lines. A pinned part runs its pinned tests and no
# other, and may hold several. Pin only a test that takes over about a sixth of the 25-minute -timeout on CockroachDB by
# itself; a slow one is spread by its time in .github/go-test-seconds.
pinned_tests() {
  case "$1" in
    play) printf '%s\n' "TestRollDamageIsFrozen 13" "TestRollAttackIsFrozen 13" "TestActionsRestIsFrozen 13" "TestCastSpellIsFrozen 14" "TestTurnOptionsAreFrozen 14" "TestTakeActionIsFrozen 14" "TestCastEndProtoIsFrozen 14" ;;
    migrations) echo "TestMigrationsUpDownUp 1" ;;
    *) ;;
  esac
}

# The parts of package $1 that no test is pinned to, one number per line.
free_parts() {
  comm -23 <(seq 1 "$(split_parts "$1")" | sort) <(pinned_tests "$1" | awk 'NF { print $2 }' | sort -u) | sort -n
}

seconds_file=$(cd "$(dirname "$0")/.." && pwd)/go-test-seconds

# The part of each test on stdin, for the split package $1: one "<part> <test>" line per test, in the order read (the header
# says how). A row of go-test-seconds whose test is gone counts for nothing.
assign_parts() {
  awk -v prefix="$1" -v free="$(free_parts "$1" | paste -sd' ' -)" '
    BEGIN {
      parts = split(free, part, " ")
      for (i = 32; i < 127; i++) code[sprintf("%c", i)] = i
    }
    function hashed(name,    i, h) {
      for (i = 1; i <= length(name); i++) h = (h * 31 + code[substr(name, i, 1)]) % 1000003
      return h % parts + 1
    }
    FILENAME == ARGV[1] { if (NF) home[$1] = $2; next }
    FILENAME == ARGV[2] { if ($1 == prefix) { slow[++timed] = $2; seconds[$2] = $3 } next }
    { test[++tests] = $1; here[$1] = 1 }
    END {
      for (i = 1; i <= tests; i++) {
        if (test[i] in home || test[i] in seconds) continue
        k = hashed(test[i])
        home[test[i]] = part[k]
        load[k] += 5 # about what a test that is not listed takes
      }
      for (i = 1; i <= timed; i++) {
        if (!(slow[i] in here) || (slow[i] in home)) continue
        least = 1
        for (k = 2; k <= parts; k++) if (load[k] + 0 < load[least] + 0) least = k
        home[slow[i]] = part[least]
        load[least] += seconds[slow[i]]
      }
      for (i = 1; i <= tests; i++) print home[test[i]], test[i]
    }' <(pinned_tests "$1") "$seconds_file" -
}

# The tests of part $1, from the lines of assign_parts on stdin.
part_of() { awk -v part="$1" '$1 == part { print $2 }'; }

# The `-run` regex of group <prefix>-<n>.
run_regex() {
  local prefix=$1 n=$2 tests
  tests=$(split_tests "$prefix" | assign_parts "$prefix" | part_of "$n" | paste -sd'|' -)
  if [ -z "$tests" ]; then
    echo "::error::$prefix part $n has no tests" >&2
    return 1
  fi
  echo "^($tests)\$"
}

# Every group there is, sorted.
all_groups() {
  local prefix g
  {
    for prefix in $split_prefixes; do
      seq -f "$prefix-%g" 1 "$(split_parts "$prefix")"
    done
    for g in $named_groups; do
      case "$g" in *-1) ;; *) echo "$g" ;; esac
    done
    echo rest
  } | sort
}

# A group in none of a workflow's matrices runs nowhere, and one in two runs twice: each workflow of "$@" must name every
# group exactly once across its `group: [...]` lines.
check_matrix() {
  local workflow listed
  for workflow in "$@"; do
    listed=$(sed -nE 's/^ +group: \[(.*)\]$/\1/p' "$workflow" | tr ',' '\n' | tr -d ' ' | sort)
    if [ "$listed" != "$(all_groups)" ]; then
      echo "::error::the go-db matrices of ${workflow##*/} do not name every group exactly once (<: missing, >: unknown or repeated):" >&2
      diff <(all_groups) <(echo "$listed") >&2 || true
      return 1
    fi
  done
}

workflows_dir=$(cd "$(dirname "$0")/../workflows" && pwd)

if [ "${1:-}" = "--check-matrix" ]; then
  shift
  if [ "$#" -eq 0 ]; then set -- "$workflows_dir/backend.yml" "$workflows_dir/nightly-hunt.yml"; fi
  check_matrix "$@"
  echo "OK: every group is named exactly once in the matrices of: ${*##*/}."
  exit 0
fi

if [ "${1:-}" = "--run" ]; then
  group=${2:?usage: go-db-shard.sh --run <group>}
  case "$group" in
    play-[1-9]|play-[1-9][0-9]|leak-[1-9]|leak-[1-9][0-9]|rules-[1-9]|migrations-[1-9])
      # A part number past the package's parts has no tests: fail, do not run nothing.
      if [ "${group#*-}" -gt "$(split_parts "${group%-*}")" ]; then
        echo "::error::unknown group: $group" >&2
        exit 1
      fi
      run_regex "${group%-*}" "${group#*-}" ;;
    *) case_packages "$group" >/dev/null; echo "" ;;
  esac
  exit 0
fi

if [ "${1:-}" = "--verify-scan" ]; then
  for prefix in $split_prefixes; do
    scanned=$(split_tests "$prefix")
    compiled=$(split_tests_compiled "$prefix")
    if [ -z "$scanned" ] || [ "$scanned" != "$compiled" ]; then
      echo "::error::the $prefix tests read from the source are not the tests go test -list prints; fix split_tests in go-db-shard.sh" >&2
      diff <(echo "$compiled") <(echo "$scanned") >&2 || true
      exit 1
    fi
    echo "OK: $(echo "$scanned" | wc -l | tr -d ' ') $prefix tests, the source reading and go test -list agree."
  done
  exit 0
fi

if [ "${1:-}" = "--check" ]; then
  check_matrix "$workflows_dir/backend.yml" "$workflows_dir/nightly-hunt.yml"
  all=$(all_packages)
  named=$(named_packages)
  # A named package that no longer exists (renamed, deleted) would silently
  # drop out of its group and run in "rest" instead: say so.
  missing=$(comm -13 <(echo "$all") <(echo "$named"))
  if [ -n "$missing" ]; then
    echo "::error::go-db-shard.sh names packages that do not exist:" >&2
    echo "$missing" >&2
    exit 1
  fi
  dup=$(echo "$named" | uniq -d)
  if [ -n "$dup" ]; then
    echo "::error::go-db-shard.sh puts a package in two groups:" >&2
    echo "$dup" >&2
    exit 1
  fi
  union=$( { echo "$named"; "$0" rest; } | sort)
  if [ "$union" != "$all" ]; then
    echo "::error::the go-db groups are not exactly 'go list ./...'" >&2
    diff <(echo "$all") <(echo "$union") >&2 || true
    exit 1
  fi
  summary=""
  for prefix in $split_prefixes; do
    parts_count=$(split_parts "$prefix")
    # Every part runs the split package, and nothing else.
    for i in $(seq 1 "$parts_count"); do
      if [ "$(case_packages "$prefix-$i")" != "$(case_packages "$prefix-1")" ]; then
        echo "::error::$prefix-$i must name only the $prefix package" >&2
        exit 1
      fi
    done
    # The parts together are exactly the package's tests, each once.
    tests=$(split_tests "$prefix")
    # A pinned test exists (a renamed or deleted one would silently fall back to a hash), is pinned once, and to a part of the package;
    # the tests that are not pinned have a part left.
    pinned=$(pinned_tests "$prefix")
    while read -r pinned_test pinned_part; do
      [ -z "$pinned_test" ] && continue
      # Not a pipe: grep -q stops at the match, and with pipefail the echo of a long list then fails the pipeline.
      if ! grep -qx "$pinned_test" <<<"$tests"; then
        echo "::error::$prefix pins $pinned_test, which is not a test of the $prefix package" >&2
        exit 1
      fi
      if [ "$pinned_part" -lt 1 ] || [ "$pinned_part" -gt "$parts_count" ]; then
        echo "::error::$prefix pins $pinned_test to part $pinned_part, but has parts 1 to $parts_count" >&2
        exit 1
      fi
    done <<<"$pinned"
    if [ -n "$pinned" ] && [ "$(echo "$pinned" | awk '{print $1}' | sort | uniq -d)" != "" ]; then
      echo "::error::$prefix pins a test twice" >&2
      exit 1
    fi
    if [ -z "$(free_parts "$prefix")" ]; then
      echo "::error::every part of $prefix is pinned: no part is left for the other tests" >&2
      exit 1
    fi
    # Read once, by the function --run reads: the parts judged here are the parts the jobs run.
    assigned=$(echo "$tests" | assign_parts "$prefix")
    parts=$(for i in $(seq 1 "$parts_count"); do part_of "$i" <<<"$assigned"; done | sort)
    if [ -z "$tests" ] || [ "$parts" != "$tests" ]; then
      echo "::error::the $prefix parts are not exactly the $prefix package's tests" >&2
      diff <(echo "$tests") <(echo "$parts") >&2 || true
      exit 1
    fi
    for i in $(seq 1 "$parts_count"); do
      if [ -z "$(part_of "$i" <<<"$assigned")" ]; then
        echo "::error::$prefix part $i has no tests" >&2
        exit 1
      fi
    done
    summary="$summary; $(echo "$tests" | wc -l | tr -d ' ') $prefix tests, every one in exactly one of $parts_count parts"
    if [ -n "$pinned" ]; then
      sizes=$(for i in $(seq 1 "$parts_count"); do part_of "$i" <<<"$assigned" | wc -l | tr -d ' '; done | paste -sd, -)
      summary="$summary ($prefix parts hold $sizes tests; pinned: $(echo "$pinned" | awk '{printf "%s%s to part %s", sep, $1, $2; sep=", "}'))"
    fi
  done
  echo "OK: $(echo "$all" | wc -l | tr -d ' ') packages, every one in exactly one group$summary."
  exit 0
fi

group=${1:?usage: go-db-shard.sh <group>|--run <group>|--check|--check-matrix|--verify-scan}
if [ "$group" = rest ]; then
  comm -23 <(all_packages) <(named_packages)
else
  case_packages "$group" | tr ' ' '\n'
fi
