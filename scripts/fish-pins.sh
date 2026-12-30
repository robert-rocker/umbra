#!/usr/bin/env bash
# fish-pins.sh — fills in the content checksums of manifests/fish.json (D29, ADR 0068).
#
# Each pin's sha256 is a content checksum, not the tarball's: GitHub does not promise
# byte-stable tarballs. It is the sha256 of the text made of one line per file the installer
# extracts (regular files under functions/, conf.d/ and completions/), sorted by relative path:
# "<relative path>\t<hex sha256 of the file>\n". internal/fishplug computes the same checksum
# from the downloaded codeload tarball and refuses a plugin that does not match.
#
# Downloading the codeload tarball directly avoids .gitattributes export-ignore/export-subst
# drift between a git clone and what `internal/fishplug` installs.
#
#   scripts/fish-pins.sh           download each pin's codeload tarball and rewrite its sha256
#   scripts/fish-pins.sh --sum DIR print the checksum of the plugin tree in DIR
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)

# sum DIR prints the content checksum of the plugin tree in DIR.
sum() {
  python3 -I - "$1" <<'PY'
import hashlib, os, sys

root = sys.argv[1]
files = {}
for top in ("functions", "conf.d", "completions"):
    for dirpath, _, names in os.walk(os.path.join(root, top)):
        for n in names:
            p = os.path.join(dirpath, n)
            if os.path.islink(p) or not os.path.isfile(p):
                continue
            rel = os.path.relpath(p, root).replace(os.sep, "/")
            with open(p, "rb") as f:
                files[rel] = hashlib.sha256(f.read()).hexdigest()
text = "".join("%s\t%s\n" % (k, files[k]) for k in sorted(files))
print(hashlib.sha256(text.encode("utf-8")).hexdigest())
PY
}

if [ "${1:-}" = "--sum" ]; then
  [ $# -eq 2 ] || { echo "usage: fish-pins.sh --sum DIR" >&2; exit 2; }
  sum "$2"
  exit 0
fi

command -v curl >/dev/null || { echo "fish-pins: curl is not installed" >&2; exit 1; }
command -v tar >/dev/null || { echo "fish-pins: tar is not installed" >&2; exit 1; }
command -v python3 >/dev/null || { echo "fish-pins: python3 is not installed" >&2; exit 1; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
MANIFEST="$ROOT/manifests/fish.json"

# "repo ref url" per pin.
pins=$(python3 -I -c '
import json, sys
for p in json.load(open(sys.argv[1]))["plugins"]:
    print(p["repo"], p["ref"], p["url"])
' "$MANIFEST")

sums="$work/sums.txt"
: > "$sums"
while read -r repo ref url; do
  safe=$(echo "$repo" | tr / _)
  tgz="$work/${safe}.tar.gz"
  dir="$work/${safe}"
  mkdir -p "$dir"
  curl -fsSL "$url" -o "$tgz"
  tar -xzf "$tgz" -C "$dir" --strip-components=1
  s=$(sum "$dir")
  if [ "$s" = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" ]; then
    echo "fish-pins: $repo@$ref extracted no files under functions/, conf.d/ or completions/" >&2
    exit 1
  fi
  echo "fish-pins: $repo@$ref $s"
  echo "$repo $s" >> "$sums"
done <<< "$pins"

python3 -I - "$MANIFEST" "$sums" <<'PY'
import json, sys

manifest, sums_file = sys.argv[1:3]
sums = dict(line.split() for line in open(sums_file) if line.strip())
with open(manifest) as f:
    doc = json.load(f)
for p in doc["plugins"]:
    p["sha256"] = sums[p["repo"]]
with open(manifest, "w") as f:
    f.write('{"plugins":[\n')
    f.write(",\n".join("  " + json.dumps(p, separators=(",", ":")) for p in doc["plugins"]))
    f.write("\n]}\n")
PY
