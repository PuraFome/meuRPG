#!/usr/bin/env bash
# The test database images of CI (docs/ci.md, "Which database the tests run on"): where they are pinned, and how the
# `go-db` jobs get them without each pulling from a registry.
#
#   database-image.sh ref  postgres|cockroach      prints the image the workflow pins, by digest
#   database-image.sh fetch postgres|cockroach     pulls it, prints the reference that served it
#   database-image.sh pull postgres|cockroach OUT  pulls it once, tags it meurpg-test-db:<engine> and saves it to OUT (.tar.gz)
#   database-image.sh load FILE                    loads a saved image, prints the local tag
#
# The pins are POSTGRES_IMAGE and COCKROACH_IMAGE in the `env:` of backend.yml, the one place of each. When a
# registry refuses (a data limit, a missing digest) or takes longer than PULL_LIMIT seconds, the next one is asked, once each.
set -euo pipefail

workflow="$(dirname "$0")/../workflows/backend.yml"

pinned() {
  local name
  case "$1" in
    postgres) name=POSTGRES_IMAGE ;;
    cockroach) name=COCKROACH_IMAGE ;;
    *) echo "::error::unknown database '$1': postgres or cockroach" >&2; exit 2 ;;
  esac
  local image
  image=$(grep -m1 -E "^[[:space:]]*$name:" "$workflow" | sed -E "s/^[[:space:]]*$name:[[:space:]]*//") || true
  if [ -z "$image" ]; then
    echo "::error::$name not found in $workflow; this script no longer matches it." >&2
    exit 1
  fi
  case "$image" in
    *@sha256:*) ;;
    *) echo "::error::$name in $workflow is not pinned by digest: $image" >&2; exit 1 ;;
  esac
  echo "$image"
}

# The registries that hold the pinned image, the pin's own first, then Google's mirror of Docker Hub and Docker Hub: the
# digest is the same, and docker refuses anything else.
fetch() {
  local image hub source code limit=${PULL_LIMIT:-180}
  image=$(pinned "$1") || return
  case "$1" in
    postgres) hub=library/postgres ;;
    cockroach) hub=cockroachdb/cockroach ;;
  esac
  for source in "$image" "mirror.gcr.io/$hub@${image##*@}" "docker.io/$hub@${image##*@}"; do
    echo "Pulling $source" >&2
    code=0
    timeout --kill-after=10 "$limit" docker pull --quiet "$source" >&2 || code=$?
    if [ "$code" = 0 ]; then
      echo "$source"
      return
    fi
    echo "::warning::$source did not serve the image (exit $code; 124 means longer than $limit s)." >&2
  done
  echo "::error::No registry served the $1 test database's image. Their messages are above." >&2
  return 1
}

case "${1:-}" in
  ref)
    pinned "${2:?postgres or cockroach}"
    ;;
  fetch)
    fetch "${2:?postgres or cockroach}"
    ;;
  pull)
    engine=${2:?postgres or cockroach}
    out=${3:?the file to save to}
    image=$(fetch "$engine")
    local_tag="meurpg-test-db:$engine"
    docker tag "$image" "$local_tag"
    docker save "$local_tag" | gzip -1 >"$out"
    ls -l "$out"
    ;;
  load)
    file=${2:?the saved image}
    loaded=$(docker load --input "$file")
    echo "$loaded"
    echo "${loaded##*: }"
    ;;
  *)
    echo "usage: database-image.sh ref|fetch|pull|load ..." >&2
    exit 2
    ;;
esac
