#!/usr/bin/env bash
# Runs the bash block under "## Quickstart" in README.md, in an empty directory,
# with pixxel-clay and pixxel-datatypes from this checkout instead of PyPI: in
# the README's `uv pip install`, and in the image that `clay build` makes.
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
if [[ $# -eq 0 ]]; then
  workdir=$(mktemp -d)
  trap 'rm -rf "$workdir"' EXIT
else
  workdir=$1
fi

quickstart=$(awk '
  /^## Quickstart/ { in_section = 1; next }
  in_section && /^## / { exit }
  in_section && /^```bash$/ { in_block = 1; next }
  in_block && /^```$/ { exit }
  in_block { print }
' "$repo/README.md")

if [[ -z "$quickstart" ]]; then
  echo "error: no bash block found under '## Quickstart' in README.md" >&2
  exit 1
fi
if ! grep -qx 'clay build' <<<"$quickstart"; then
  echo "error: the README Quickstart has no 'clay build' line" >&2
  exit 1
fi

mkdir -p "$workdir"
sdk="$workdir/clay-sdk"
uv build --quiet --wheel --out-dir "$sdk" "$repo/python"
uv build --quiet --wheel --out-dir "$sdk" "$repo/proto/python"
wheels=("$sdk"/pixxel_clay-*.whl "$sdk"/pixxel_datatypes-*.whl)

# `clay build` uses ./Dockerfile when it exists. This one is the generated
# Dockerfile, with the wheels overriding the PyPI pin.
use_local_sdk_in_image() {
  mkdir -p .clay-sdk
  cp "$sdk"/*.whl .clay-sdk/
  (
    cd .clay-sdk
    printf 'pixxel-clay @ file:///tmp/clay-sdk/%s\npixxel-datatypes @ file:///tmp/clay-sdk/%s\n' \
      pixxel_clay-*.whl pixxel_datatypes-*.whl >overrides.txt
  )
  clay dockerfile | awk '
    /^RUN uv pip install/ {
      print "COPY .clay-sdk /tmp/clay-sdk"
      sub(/^RUN /, "RUN UV_OVERRIDE=/tmp/clay-sdk/overrides.txt ")
      patched = 1
    }
    { print }
    END { if (!patched) { print "error: no RUN uv pip install line in the generated Dockerfile" > "/dev/stderr"; exit 1 } }
  ' >Dockerfile
}
export -f use_local_sdk_in_image
export sdk

quickstart=$(awk '/^clay build$/ { print "use_local_sdk_in_image" } { print }' <<<"$quickstart")

overrides="$sdk/overrides.txt"
printf 'pixxel-clay @ file://%s\npixxel-datatypes @ file://%s\n' "${wheels[@]}" >"$overrides"

cd "$workdir"
UV_OVERRIDE="$overrides" bash -euxo pipefail -c "$quickstart"
