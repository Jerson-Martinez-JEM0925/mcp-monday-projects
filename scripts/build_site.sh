#!/usr/bin/env bash
# Assemble the static GitHub Pages site into ./_site (no build toolchain).
# The SVG diagrams live in docs/assets and are copied in, so they have one source.
# Usage: bash scripts/build_site.sh [out_dir]
set -euo pipefail
out="${1:-_site}"
root="$(cd "$(dirname "$0")/.." && pwd)"
rm -rf "${root:?}/${out}"
mkdir -p "${root}/${out}"
cp -R "${root}/site/." "${root}/${out}/"
cp "${root}"/docs/assets/*.svg "${root}/${out}/assets/"
python3 "${root}/scripts/check_site.py" "${root}/${out}"
