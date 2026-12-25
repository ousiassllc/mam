#!/usr/bin/env bash
# Builds the wheels GPT-SoVITS needs on Apple Silicon that PyPI only publishes as source (spec/architecture/model-manager/
# local-runtime.md §16.2): the sdists of sources.txt, verified against their SHA-256 and built unmodified.
# Usage: build.sh PYTHON OUTDIR    PYTHON is a CPython 3.10; OUTDIR must not exist. Run by
# .github/workflows/gptsovits-macos-wheels.yml; it publishes nothing.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
python="$1"
out="$2"
work="$(mktemp -d "${TMPDIR:-/tmp}/gptsovits-macos-XXXXXX")"
trap 'rm -rf "$work"' EXIT
mkdir "$out" "$work/src" "$work/licenses"

while read -r sha url; do
  file="${url##*/}"
  curl -fsSL --retry 3 -o "$work/src/$file" "$url"
  echo "$sha  $work/src/$file" | shasum -a 256 -c -
done <"$here/sources.txt"

"$python" -m venv "$work/venv"
pip="$work/venv/bin/python -m pip"
$pip install --require-hashes --only-binary :all: -r "$here/build-requirements.txt"
# cmake of the venv, not the runner's (pyopenjtalk runs it). No build isolation: it would fetch unpinned build tools.
PATH="$work/venv/bin:$PATH" $pip wheel --no-deps --no-build-isolation --no-cache-dir -w "$out" "$work"/src/*.tar.gz

# The licenses travel with the wheels: the ones inside the sdists, and jieba's (its two sdists ship none).
tar -xzf "$work"/src/pyopenjtalk-*.tar.gz -C "$work/licenses"
# All in one directory: a -C next to -T is applied before the names of -T are read by bsdtar (macOS), after them by GNU tar.
cp "$here/LICENSE.jieba" "$work/licenses/"
(cd "$work/licenses" && find . -type f \( -name 'LICENSE*' -o -name COPYING \) -print0 | tar --null -czf "$work/licenses.tar.gz" -T -)
cp "$work/licenses.tar.gz" "$here/sources.txt" "$out/"

(cd "$out" && shasum -a 256 -- *.whl >SHA256SUMS)
"$python" - "$out" <<'PY'
import hashlib, json, pathlib, sys

out = pathlib.Path(sys.argv[1])
wheels = [{"file": w.name, "size": w.stat().st_size, "sha256": hashlib.sha256(w.read_bytes()).hexdigest()} for w in sorted(out.glob("*.whl"))]
(out / "manifest.json").write_text(json.dumps({"wheels": wheels}, indent=2) + "\n")
PY
cat "$out/manifest.json"
