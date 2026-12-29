#!/usr/bin/env bash
# The code every session writes may not grow past the numbers of lines committed for it in .github/play-cap. Four counts,
# so that a line moved out of one place shows in another:
#
#   play    the files directly in backend/internal/play: logic that does not need the store, the transport or the Service
#           goes to a subpackage of play (docs/architecture), so the package every session edits stops being the place
#           where each feature lands
#   total   the files of backend/internal/play and of every directory below it
#   rules   the files of backend/internal/rules and of every directory below it
#   web     the files of web/src
#
#   play-cap.sh           check the counts against their caps (CI runs this, in the backend and in the web workflow)
#   play-cap.sh --lower   write down each cap that is over its count; it never raises one
#
# .github/play-cap holds one line for each, "<name> <lines>".
# It counts the lines (wc -l) of the hand-written files that are no test:
#
#   Go    *.go without *_test.go, testdata/ and the generated files ("// Code generated ... DO NOT EDIT.", as in
#         go-complexity.sh)
#   web   *.ts, *.html and *.scss without src/gen/, *.spec.ts and the tests' helpers (test-*.ts, *-testing*.ts, *-fake.ts)
#
# It prints the files of each count, and the functions of a Go one (lines that start with `func `), and caps neither.
#
# A count under its cap passes, and the check says that the number can go down; `--lower` (or an
# edit of the file) records it. The numbers go down with each clean-up. Raising one is an edit of
# .github/play-cap that the reviewer sees:
#   play               with one sentence in the PR body on why the lines cannot go to a subpackage;
#   total, rules, web  only in the PR that adds agreed new behaviour, by what that behaviour needs, and the PR
#                      body says which one. A move does not raise them: the same PR takes out as many lines
#                      as the move's border adds.
# When two PRs of a train both edit the file, the merge recounts: run the script on the merged tree
# and write the counts it prints (or `--lower`). It never adds the two edits.
#
# Bash 3.2 compatible (macOS's /bin/bash): no associative arrays, no mapfile.
set -euo pipefail

mode=check
case "${1:-}" in
  "") ;;
  --lower) mode=lower ;;
  *)
    echo "usage: play-cap.sh [--lower]" >&2
    exit 2
    ;;
esac

repo=$(cd "$(dirname "$0")/../.." && pwd)
cap_file="$repo/.github/play-cap"
cd "$repo/backend"

# The counts, in the order of the file. caps, counts hold their numbers in the same order.
names=(play total rules web)
places=("backend/internal/play" "backend/internal/play and below" "backend/internal/rules and below" "web/src")
caps=("" "" "" "")
counts=("" "" "" "")

form='.github/play-cap must hold four lines, "play <lines>", "total <lines>", "rules <lines>" and "web <lines>", each with one whole number'
if [ ! -f "$cap_file" ]; then
  echo "::error::$cap_file is missing: $form" >&2
  exit 2
fi
bad_cap_file() {
  echo "::error file=.github/play-cap::$form; $1" >&2
  exit 2
}
line_form='^(play|total|rules|web) ([0-9]+)$'
while IFS= read -r line || [ -n "$line" ]; do
  [[ $line =~ $line_form ]] || bad_cap_file "found the line: $(printf '%q' "$line")"
  for i in "${!names[@]}"; do
    [ "${names[$i]}" = "${BASH_REMATCH[1]}" ] || continue
    [ -z "${caps[$i]}" ] || bad_cap_file "found two ${names[$i]} lines"
    caps[i]=${BASH_REMATCH[2]}
  done
done < "$cap_file"
for i in "${!names[@]}"; do
  [ -n "${caps[$i]}" ] || bad_cap_file "the ${names[$i]} line is missing"
done

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# go_files <directory> [find option]: the non-test Go files below a directory of backend/.
go_files() {
  local dir=$1
  shift
  find "$dir" "$@" -name testdata -prune -o -name '*.go' ! -name '*_test.go' -print
}
# files_of <name>: the files a count reads, relative to backend/.
files_of() {
  case "$1" in
    play) go_files internal/play -maxdepth 1 ;;
    total) go_files internal/play ;;
    rules) go_files internal/rules ;;
    web)
      find ../web/src -path ../web/src/gen -prune -o \( -name '*.ts' -o -name '*.html' -o -name '*.scss' \) \
        ! -name '*.spec.ts' ! -name 'test-*.ts' ! -name '*-testing*.ts' ! -name '*-fake.ts' -print
      ;;
  esac
}

for i in "${!names[@]}"; do
  name=${names[$i]}
  files_of "$name" | LC_ALL=C sort > "$tmp/all"
  if [ ! -s "$tmp/all" ]; then
    echo "::error::play-cap.sh found no file to count in ${places[$i]}" >&2
    exit 2
  fi
  xargs grep -L -E '^// Code generated .* DO NOT EDIT\.$' < "$tmp/all" > "$tmp/$name" || true
  if [ ! -s "$tmp/$name" ]; then
    echo "::error::play-cap.sh found no hand-written file in ${places[$i]}" >&2
    exit 2
  fi
  counts[i]=$(xargs cat < "$tmp/$name" | wc -l | tr -d '[:space:]')
  what="$(wc -l < "$tmp/$name" | tr -d '[:space:]') files"
  if [ "$name" != web ]; then
    what="$what, $(xargs grep -h -c '^func ' < "$tmp/$name" | awk '{ n += $1 } END { print n + 0 }') functions"
  fi
  echo "${places[$i]}: ${counts[$i]} lines in $what ($name cap ${caps[$i]} lines)"
done

status=0
for i in "${!names[@]}"; do
  name=${names[$i]}
  lines=${counts[$i]}
  cap=${caps[$i]}
  if [ "$lines" -gt "$cap" ]; then
    if [ "$name" = play ]; then
      todo="Put the logic that needs no store, transport or Service in a subpackage of play in this PR; if the lines have to stay, raise play in .github/play-cap in this PR and say why in the description."
    else
      todo="Only a PR that adds agreed new behaviour raises $name in .github/play-cap, by what that behaviour needs, and its description says which one. A move does not raise it: the same PR takes out as many lines as the move's border adds."
    fi
    echo "::error file=.github/play-cap::${places[$i]}: $lines lines, over the $name cap of $cap. $todo"
    echo "Largest files of the $name count (yours are in your diff):"
    xargs wc -l < "$tmp/$name" | grep -v ' total$' | sed 's# \.\./# #' | LC_ALL=C sort -rn | sed -n 1,10p
    status=1
  elif [ "$lines" -lt "$cap" ]; then
    if [ "$mode" = lower ]; then
      echo "Lowered $name in .github/play-cap from $cap to $lines."
      caps[i]=$lines
    else
      echo "::notice file=.github/play-cap::The $name count ($lines) is under its cap ($cap): the number can go down to $lines (play-cap.sh --lower)."
    fi
  fi
done

if [ "$mode" = lower ]; then
  for i in "${!names[@]}"; do echo "${names[$i]} ${caps[$i]}"; done > "$tmp/caps"
  cmp -s "$tmp/caps" "$cap_file" || cat "$tmp/caps" > "$cap_file"
fi
exit "$status"
