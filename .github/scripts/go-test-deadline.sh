#!/usr/bin/env bash
# The `-exec` program of a `go test`: runs each test binary with a -test.timeout that ends by the job's deadline, so a
# stuck test is named ("test timed out", "running tests:") before the runner stops the job. It runs when the binary
# starts, after the compile, and only ever shortens the limit `go test` passed.
#
#   go test -exec <this file> ...
#
# GO_TEST_DEADLINE: the time the tests must have ended, in seconds since the epoch.
set -euo pipefail

deadline=${GO_TEST_DEADLINE:?GO_TEST_DEADLINE is not set}
binary=$1
shift
left=$((deadline - $(date +%s)))
if ((left < 1)); then left=1; fi

args=()
for arg in "$@"; do
  # go test passes its -timeout as a Go duration: 25m0s, 1h40m0s.
  if [[ $arg =~ ^-test\.timeout=(([0-9]+)h)?(([0-9]+)m)?([0-9]+)s$ ]]; then
    own=$((${BASH_REMATCH[2]:-0} * 3600 + ${BASH_REMATCH[4]:-0} * 60 + ${BASH_REMATCH[5]}))
    if ((left < own)); then
      echo "go-test-deadline: the job leaves ${left} s, less than the ${own} s of -timeout: -test.timeout=${left}s" >&2
      arg=-test.timeout=${left}s
    fi
  fi
  args+=("$arg")
done
exec "$binary" ${args[@]+"${args[@]}"}
