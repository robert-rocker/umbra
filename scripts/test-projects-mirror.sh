#!/usr/bin/env bash
# test-projects-mirror.sh — scripts/mirror.sh (the project mirrors, ADR 0045) on a stand-in
# monorepo and local bare mirrors; nothing leaves this machine.
# Prints ok/FAIL per check and "projects mirror: N failure(s)" last; exits 1 on any failure.
set -euo pipefail
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
T=$(mktemp -d)
trap 'chmod -R u+w "$T" 2>/dev/null; rm -rf "$T"' EXIT
fails=0
check() { if eval "$2" >"$T/out" 2>&1; then echo "  ok   $1"; else echo "  FAIL $1"; sed 's/^/       /' "$T/out" | tail -n 5; fails=$((fails + 1)); fi; }
id=(-c user.name=Test -c user.email=1+test@users.noreply.github.com)
# The fixtures commit and tag with this identity whatever the machine's git config holds (a CI
# runner has none). mirror.sh sets its own for the snapshot commits, which the checks assert.
export GIT_AUTHOR_NAME=Test GIT_AUTHOR_EMAIL=1+test@users.noreply.github.com
export GIT_COMMITTER_NAME=Test GIT_COMMITTER_EMAIL=1+test@users.noreply.github.com
M=$T/mirrors/theme.git

# A project whose mirror is already at its split pushes nothing, so a main push that does not
# touch it needs no credentials.
S=$T/subtree
git init -q -b main "$S" && mkdir -p "$S/scripts" "$S/themes/t"
cp "$ROOT/scripts/mirror.sh" "$S/scripts/" && printf 'themes/t\ttheme\tpublic\n' >"$S/projects.tsv"
echo base >"$S/README.md" && git -C "$S" add -A && git "${id[@]}" -C "$S" commit -qm base
echo one >"$S/themes/t/colors" && git -C "$S" add -A && git "${id[@]}" -C "$S" commit -qm "theme one"
git init -q --bare -b main "$M"
git -C "$S" push -q "$M" "$(git -C "$S" subtree split -q --prefix=themes/t HEAD):refs/heads/main"
git -C "$M" tag mirror-tag main
old=$(git -C "$M" rev-parse main)
echo other >>"$S/README.md" && git -C "$S" add -A && git "${id[@]}" -C "$S" commit -qm "not the theme"
mirror() { (cd "$1" && shift && MIRROR_URL_BASE=file://$T/mirrors "$@" scripts/mirror.sh refs/heads/main); }
# A push that cannot authenticate: every push goes to a repository that does not exist.
nopush=(env GIT_CONFIG_COUNT=1 "GIT_CONFIG_KEY_0=url.file://$T/nowhere/.pushInsteadOf" "GIT_CONFIG_VALUE_0=file://$T/mirrors/")
check "mirror.sh: an up-to-date project pushes nothing" "mirror $S ${nopush[*]} >$T/log && grep -q 'up to date' $T/log"
echo two >"$S/themes/t/colors" && git -C "$S" add -A && git "${id[@]}" -C "$S" commit -qm "theme two"
check "mirror.sh: a changed project is pushed" "mirror $S env >$T/log && [ \$(git -C $M show main:colors) = two ]"

# The monorepo restarts: one fresh orphan root holding the theme, with a changed file.
N=$T/fresh
git init -q -b main "$N" && mkdir -p "$N/scripts" "$N/themes/t"
cp "$ROOT/scripts/mirror.sh" "$N/scripts/" && cp "$S/projects.tsv" "$N/"
echo base >"$N/README.md" && echo three >"$N/themes/t/colors"
git -C "$N" add -A && git "${id[@]}" -C "$N" commit -qm "fresh root"
prev=$(git -C "$M" rev-parse main)
who='Robert Carrillo <32170285+robert-rocker@users.noreply.github.com>'
check "mirror.sh: a project with a new root is snapshotted, not forced" "mirror $N env >$T/log \
  && [ \$(git -C $M rev-parse main^) = $prev ] \
  && [ \$(git -C $M show main:colors) = three ] \
  && [ \"\$(git -C $M log -1 --format=%s main)\" = \"Snapshot of themes/t at \$(git -C $N rev-parse HEAD)\" ] \
  && [ \"\$(git -C $M log -1 --format='%an <%ae>|%cn <%ce>' main)\" = '$who|$who' ] \
  && git -C $M rev-parse -q --verify refs/tags/mirror-tag >/dev/null \
  && git -C $M merge-base --is-ancestor $old main"

# Same tree, new root: the mirror (now holding the snapshot) already has the content, so
# nothing is pushed (no credentials here, so a push would fail).
git init -q --bare -b main "$T/mirrors/same.git"
git -C "$M" push -q "$T/mirrors/same.git" main
same=$(git -C "$T/mirrors/same.git" rev-parse main)
printf 'themes/t\tsame\tpublic\n' >"$N/projects.tsv" && git -C "$N" add -A && git "${id[@]}" -C "$N" commit -qm "same project list"
check "mirror.sh: a new root with the same tree pushes nothing" "mirror $N ${nopush[*]} >$T/log && grep -q 'up to date' $T/log && [ \$(git -C $T/mirrors/same.git rev-parse main) = $same ]"

# Tags on a new root, for project "same" (N's theme is "three"; its mirror's main holds it).
SM=$T/mirrors/same.git
tagmirror() { (cd "$N" && MIRROR_URL_BASE=file://$T/mirrors scripts/mirror.sh refs/tags/same/"$1"); }
git -C "$N" tag -a -m t same/v1.0.0 HEAD
check "mirror.sh: a tag on a new root with main's tree lands on main's tip" "tagmirror v1.0.0 >$T/log && [ \$(git -C $SM rev-parse refs/tags/v1.0.0^{commit}) = \$(git -C $SM rev-parse main) ]"
echo four >"$N/themes/t/colors" && git -C "$N" add -A && git "${id[@]}" -C "$N" commit -qm "theme four"
git -C "$N" tag -a -m t same/v1.0.1 HEAD
before=$(git -C "$SM" for-each-ref)
check "mirror.sh: a tag on a new root with a changed tree is refused" "! tagmirror v1.0.1 >$T/log 2>&1 && grep -q 'push main first' $T/log && [ \"\$(git -C $SM for-each-ref)\" = \"$before\" ]"

echo "projects mirror: $fails failure(s)"
[ "$fails" = 0 ]
