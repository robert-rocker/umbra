# shellcheck shell=bash
# doclinks.sh — relative links in Markdown point at files that exist. One copy for scripts/verify.sh
# (every tracked .md) and scripts/hooks/pre-commit (staged .md). Plain bash, so it also runs where
# Python does not (Git Bash on Windows). Sourced, not run.
#
# Skipped, as before: links inside inline code, links with a scheme (https:, mailto:), and anchors
# in the same file (#x). A link's #anchor is dropped; the file must exist relative to the .md.

# doclinks_scan <path>: reads that file's content on stdin; prints "broken link: <path> -> <target>"
# and returns 1 at the first broken link.
doclinks_scan() {
  local path=$1 dir target
  dir=$(dirname "$path")
  # shellcheck disable=SC2016 # the backticks are literal
  while IFS= read -r target; do
    target=${target#](}
    target=${target%)}
    [[ $target =~ ^[a-z][a-z0-9+.-]*: || $target == \#* ]] && continue
    target=${target%%#*}
    [ -e "$dir/$target" ] || { echo "broken link: $path -> $target"; return 1; }
  done < <(sed 's/`[^`]*`//g' | grep -oE '\]\([^)[:space:]]+\)' || true)
}
