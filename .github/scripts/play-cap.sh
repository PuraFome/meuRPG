#!/usr/bin/env bash
# The package backend/internal/play may not grow past the number of lines committed for it in
# .github/play-cap: logic that does not need the store, the transport or the Service goes to a
# subpackage of play (docs/architecture), so the package every session edits stops being the
# place where each feature lands. play and everything below it may not grow past a second number, so
# that a move to a subpackage does not hide growth.
#
#   play-cap.sh           check the two counts against their caps (CI runs this)
#   play-cap.sh --lower   write down each cap that is over its count; it never raises one
#
# .github/play-cap holds two lines, "play <lines>" and "total <lines>".
# It counts the lines (wc -l) of the hand-written, non-test Go files (generated files,
# "// Code generated ... DO NOT EDIT.", and testdata/ are left out, as in go-complexity.sh):
#
#   play    the files directly in backend/internal/play
#   total   the files of backend/internal/play and of every directory below it
#
# It prints the files and the functions (lines that start with `func `) of each, and caps neither.
#
# A count under its cap passes, and the check says that the number can go down; `--lower` (or an
# edit of the file) records it. Both numbers go down with each clean-up. Raising one is an edit of
# .github/play-cap that the reviewer sees:
#   play    with one sentence in the PR body on why the lines cannot go to a subpackage;
#   total   only in the PR that adds agreed new behaviour, by what that behaviour needs, and the PR
#           body says which one. A move to a subpackage does not raise it: the same PR takes out
#           as many lines as the move's border adds.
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

form='.github/play-cap must hold two lines, "play <lines>" and "total <lines>", each with one whole number'
if [ ! -f "$cap_file" ]; then
  echo "::error::$cap_file is missing: $form" >&2
  exit 2
fi
bad_cap_file() {
  echo "::error file=.github/play-cap::$form; $1" >&2
  exit 2
}
play_cap=
total_cap=
line_form='^(play|total) ([0-9]+)$'
while IFS= read -r line || [ -n "$line" ]; do
  [[ $line =~ $line_form ]] || bad_cap_file "found the line: $(printf '%q' "$line")"
  case "${BASH_REMATCH[1]}" in
    play)
      [ -z "$play_cap" ] || bad_cap_file "found two play lines"
      play_cap=${BASH_REMATCH[2]}
      ;;
    total)
      [ -z "$total_cap" ] || bad_cap_file "found two total lines"
      total_cap=${BASH_REMATCH[2]}
      ;;
  esac
done < "$cap_file"
[ -n "$play_cap" ] || bad_cap_file "the play line is missing"
[ -n "$total_cap" ] || bad_cap_file "the total line is missing"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# count <name> [find option]: lists in $tmp/<name> the hand-written, non-test Go files that find
# reaches from internal/play (relative to backend/), and sets lines, files and funcs from them.
count() {
  local name=$1
  shift
  find internal/play "$@" -name testdata -prune -o -name '*.go' ! -name '*_test.go' -print | LC_ALL=C sort > "$tmp/all"
  if [ ! -s "$tmp/all" ]; then
    echo "::error::play-cap.sh found no Go file in backend/internal/play" >&2
    exit 2
  fi
  xargs grep -L -E '^// Code generated .* DO NOT EDIT\.$' < "$tmp/all" > "$tmp/$name" || true
  if [ ! -s "$tmp/$name" ]; then
    echo "::error::play-cap.sh found no hand-written Go file in backend/internal/play" >&2
    exit 2
  fi
  files=$(wc -l < "$tmp/$name" | tr -d '[:space:]')
  lines=$(xargs cat < "$tmp/$name" | wc -l | tr -d '[:space:]')
  funcs=$(xargs grep -h -c '^func ' < "$tmp/$name" | awk '{ n += $1 } END { print n + 0 }')
}

count play -maxdepth 1
play=$lines
echo "backend/internal/play: $play lines in $files files, $funcs functions (play cap $play_cap lines)"
count total
total=$lines
echo "backend/internal/play and below: $total lines in $files files, $funcs functions (total cap $total_cap lines)"

status=0
# over <name> <what was counted> <lines> <cap> <what to do>
over() {
  [ "$3" -gt "$4" ] || return 0
  echo "::error file=.github/play-cap::$2: $3 lines, over the $1 cap of $4. $5"
  echo "Largest files of the $1 count (yours are in your diff):"
  xargs wc -l < "$tmp/$1" | grep -v ' total$' | LC_ALL=C sort -rn | sed -n 1,10p
  status=1
}
over play "backend/internal/play" "$play" "$play_cap" "Put the logic that needs no store, transport or Service in a subpackage of play in this PR; if the lines have to stay, raise play in .github/play-cap in this PR and say why in the description."
over total "backend/internal/play and everything below it" "$total" "$total_cap" "Only a PR that adds agreed new behaviour raises total in .github/play-cap, by what that behaviour needs, and its description says which one. A move to a subpackage does not raise it: the same PR takes out as many lines as the move's border adds."

# under <name> <lines> <cap>
under() {
  [ "$2" -lt "$3" ] || return 0
  if [ "$mode" = lower ]; then
    echo "Lowered $1 in .github/play-cap from $3 to $2."
  else
    echo "::notice file=.github/play-cap::The $1 count ($2) is under its cap ($3): the number can go down to $2 (play-cap.sh --lower)."
  fi
}
under play "$play" "$play_cap"
under total "$total" "$total_cap"

if [ "$mode" = lower ] && { [ "$play" -lt "$play_cap" ] || [ "$total" -lt "$total_cap" ]; }; then
  if [ "$play" -lt "$play_cap" ]; then play_cap=$play; fi
  if [ "$total" -lt "$total_cap" ]; then total_cap=$total; fi
  printf 'play %s\ntotal %s\n' "$play_cap" "$total_cap" > "$cap_file"
fi
exit "$status"
