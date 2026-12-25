#!/usr/bin/env bash
# No hand-written Go file of backend/ may pass 800 lines, but for the ones listed in
# .github/go-long-files, and none of those may pass the length written beside its name. A file holds
# one subject and its name says which: a long one is cut by subject, in the same package.
#
#   go-file-length.sh           check the files against the limit and the list (CI runs this)
#   go-file-length.sh --lower   write the shorter lengths down, and take out of the list the files
#                               that are gone or within the limit
#
# It counts the lines (wc -l) of the non-test Go files (generated files, "// Code generated ...
# DO NOT EDIT.", and testdata/ are left out, as in go-complexity.sh). The list may only shrink: a
# listed file that is gone or within the limit fails until --lower takes its name out, so it cannot
# grow back. Adding a name or raising a length is an edit that the reviewer sees; --lower does
# neither.
#
# Bash 3.2 compatible (macOS's /bin/bash): no associative arrays, no mapfile.
set -euo pipefail

limit=800
mode=check
case "${1:-}" in
  "") ;;
  --lower) mode=lower ;;
  *)
    echo "usage: go-file-length.sh [--lower]" >&2
    exit 2
    ;;
esac

repo=$(cd "$(dirname "$0")/../.." && pwd)
list="$repo/.github/go-long-files"
cd "$repo/backend"

if [ ! -f "$list" ]; then
  echo "::error::$list is missing: it names the files that may pass $limit lines" >&2
  exit 2
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

find . -name '*.go' ! -name '*_test.go' ! -path '*/testdata/*' -print | sed 's|^\./||' | LC_ALL=C sort > "$tmp/all"
if [ ! -s "$tmp/all" ]; then
  echo "::error::go-file-length.sh found no Go file in backend/" >&2
  exit 2
fi
xargs grep -L -E '^// Code generated .* DO NOT EDIT\.$' < "$tmp/all" > "$tmp/files" || true
xargs wc -l < "$tmp/files" | awk -v limit="$limit" '$2 != "total" && $1 > limit { print $2, $1 }' | LC_ALL=C sort > "$tmp/long"

# One line for each file that breaks a rule or could be lowered: new, grown, stale or shorter.
awk -v limit="$limit" '
  FILENAME == ARGV[1] { cap[$1] = $2; next }
  { long[$1] = 1 }
  !($1 in cap) { print "new", $1, $2, limit; next }
  $2 > cap[$1] { print "grown", $1, $2, cap[$1] }
  $2 < cap[$1] { print "shorter", $1, $2, cap[$1] }
  END { for (f in cap) if (!(f in long)) print "stale", f, 0, cap[f] }
' "$list" "$tmp/long" | LC_ALL=C sort > "$tmp/found"

if [ "$mode" = lower ]; then
  awk 'NR == FNR { now[$1] = $2; next } $1 in now { print $1, (now[$1] < $2 ? now[$1] : $2) }' "$tmp/long" "$list" | LC_ALL=C sort > "$tmp/list"
  cp "$tmp/list" "$list"
  grep -v -E '^(stale|shorter) ' "$tmp/found" > "$tmp/left" || true
  mv "$tmp/left" "$tmp/found"
fi

status=0
while read -r what name lines cap; do
  case "$what" in
    new) echo "::error file=backend/$name::backend/$name has $lines lines, over the limit of $cap. Cut it by subject into files of the same package." ;;
    grown) echo "::error file=backend/$name::backend/$name has $lines lines, over the $cap that .github/go-long-files gives it. Put the new code in a file of its own subject, or move a function out." ;;
    stale) echo "::error file=.github/go-long-files::$name is gone or within $limit lines: run .github/scripts/go-file-length.sh --lower." ;;
    shorter) echo "::notice file=.github/go-long-files::$name is down to $lines lines from $cap: .github/scripts/go-file-length.sh --lower writes it down." && continue ;;
  esac
  status=1
done < "$tmp/found"

echo "backend/: $(wc -l < "$tmp/files" | tr -d '[:space:]') hand-written files, $(wc -l < "$tmp/long" | tr -d '[:space:]') over $limit lines"
exit "$status"
