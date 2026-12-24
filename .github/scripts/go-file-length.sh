#!/usr/bin/env bash
# No hand-written Go file of backend/ may pass 800 lines, but for the ones listed in
# .github/go-long-files. A file holds one subject and its name says which: a long one is cut by
# subject, in the same package.
#
#   go-file-length.sh           check the files against the limit and the list (CI runs this)
#   go-file-length.sh --lower   take out of the list the files that are gone or within the limit
#
# It counts the lines (wc -l) of the non-test Go files (generated files, "// Code generated ...
# DO NOT EDIT.", and testdata/ are left out, as in go-complexity.sh). The list may only shrink: a
# listed file that is gone or within the limit fails until --lower takes its name out, so it cannot
# grow back. Adding a name is an edit that the reviewer sees; --lower never adds one.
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
cut -d' ' -f1 "$tmp/long" > "$tmp/names"
LC_ALL=C sort "$list" > "$tmp/listed"

LC_ALL=C comm -13 "$tmp/names" "$tmp/listed" > "$tmp/stale"
if [ -s "$tmp/stale" ] && [ "$mode" = lower ]; then
  LC_ALL=C comm -12 "$tmp/names" "$tmp/listed" > "$list"
  echo "Took out of .github/go-long-files:"
  cat "$tmp/stale"
  : > "$tmp/stale"
fi

status=0
while read -r name lines; do
  if ! grep -qxF "$name" "$tmp/listed"; then
    echo "::error file=backend/$name::backend/$name has $lines lines, over the limit of $limit. Cut it by subject into files of the same package."
    status=1
  fi
done < "$tmp/long"
while read -r name; do
  echo "::error file=.github/go-long-files::$name is gone or within $limit lines: run .github/scripts/go-file-length.sh --lower."
  status=1
done < "$tmp/stale"

echo "backend/: $(wc -l < "$tmp/files" | tr -d '[:space:]') hand-written files, $(wc -l < "$tmp/names" | tr -d '[:space:]') over $limit lines"
exit "$status"
