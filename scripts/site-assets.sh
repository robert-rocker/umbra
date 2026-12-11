#!/usr/bin/env bash
# site-assets.sh — the homepage images (ADR 0020): WebP copies of the theme repo's preview and
# wallpapers, converted as P9 prescribes. Re-run after the operator's screenshot replaces
# themes/omarchy/umbra/preview.png.
set -euo pipefail
# The umbrella is this script's repository; UMBRA_ROOT overrides.
ROOT=${UMBRA_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
T=$ROOT/themes/omarchy/umbra
A=$ROOT/site/assets
command -v magick >/dev/null || { echo "magick is missing: sudo pacman -S imagemagick  (or: sudo apt-get install imagemagick)" >&2; exit 1; }
mkdir -p "$A"
magick "$T/preview.png" -strip -resize '1200>' -quality 80 "$A/umbra-preview.webp"
for w in penumbra glitch; do
  magick "$T/backgrounds/umbra-$w.png" -strip -resize '1200>' -quality 80 "$A/wallpaper-$w.webp"
done
stat -c '%s %n' "$A"/*.webp
