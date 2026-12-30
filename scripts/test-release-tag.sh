#!/usr/bin/env bash
# test-release-tag.sh — release-tag.sh against a local origin: the tag each kind of merge gets, and
# how tag.yml starts the release. Prints PASS/FAIL per check; exits non-zero on a FAIL.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
failed=0
export RETRY_DELAY=0 GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null

git init -q --bare "$T/origin"
git init -q "$T/work"
cd "$T/work"
git remote add origin "$T/origin"
commit() { git -c user.name=tester -c user.email=tester@example.com -c commit.gpgsign=false commit -q --allow-empty -m "$1"; }

is() { # is <name> <want> <got>
  if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1: got '$3', want '$2'"; failed=$((failed + 1)); fi
}
# merge <want> <base> <title> [branch]: one more merge, its tag stays for the next ones.
merge() {
  commit "$3"
  is "$2 <- ${4:-topic} \"$3\"" "$1" "$(bash "$ROOT/scripts/release-tag.sh" "$2" "$3" "${4:-topic}" "$(git rev-parse HEAD)" 2>/dev/null)"
}

commit start
for n in 1 2 5; do git push -q origin "HEAD:refs/tags/v3.0.0-rc.$n"; done
git push -q origin HEAD:refs/tags/omarchy-umbra-theme/v9.0.0

merge v3.0.1 main "fix(setup): first release"
merge "" main "docs: a page" fix/page
merge "" main "Release notes, reworded"
merge v3.0.2 main "Repair the thing" fix/thing
merge v3.1.0 main "feat(tui)!: a screen"
merge v4.0.0 main "Release: four"
merge v4.0.1-rc.1 dev "chore: tidy"
merge v4.0.1-rc.2 dev "fix: a"
merge v4.1.0-rc.1 dev "feat: b"
merge v4.1.0-rc.2 dev "fix: c"
merge "" dev "chore: sync" main
merge v4.0.1 main "fix: urgent"
for n in 3 4 5 6 7 8 9 10 11; do merge "v4.1.0-rc.$n" dev "docs: $n"; done
merge v4.1.0 main "Dev" dev
is "a re-run keeps its tag" v4.1.0 "$(bash "$ROOT/scripts/release-tag.sh" main "Dev" dev "$(git rev-parse HEAD)")"
merge v4.2.0-rc.1 dev "feat: d"
merge v4.2.0 main "fix: titled lower than its candidates" dev
merge v5.0.0 main "release: five" dev
merge v5.0.1-rc.1 dev "fix: \$(touch $T/pwned) \`touch $T/pwned\`"
is "a title is never run" no "$([ -e "$T/pwned" ] && echo yes || echo no)"

# Another merge takes the tag between the count and the push: the hook lets it win once.
cat >"$T/origin/hooks/pre-receive" <<H
#!/bin/sh
rm "\$0"
env -u GIT_QUARANTINE_PATH git update-ref refs/tags/v5.0.1 $(git rev-parse HEAD~1)
exit 1
H
chmod +x "$T/origin/hooks/pre-receive"
merge v5.0.2 main "fix: at the same time"

commit denied
printf '#!/bin/sh\nexit 1\n' >"$T/origin/hooks/pre-receive"
chmod +x "$T/origin/hooks/pre-receive"
rc=0; bash "$ROOT/scripts/release-tag.sh" main "fix: x" topic "$(git rev-parse HEAD)" >/dev/null 2>&1 || rc=$?
is "a refused push fails" 1 "$rc"
rc=0; bash "$ROOT/scripts/release-tag.sh" other "fix: x" topic "$(git rev-parse HEAD)" >/dev/null 2>&1 || rc=$?
is "another base is refused" 2 "$rc"

# A tag pushed with the workflow's own token starts nothing: tag.yml must start release.yml itself.
wf=$ROOT/.github/workflows
# shellcheck disable=SC2016 # the text of the workflow
is "tag.yml starts the release" 1 "$(grep -c 'gh workflow run release.yml --ref "\$tag"' "$wf/tag.yml")"
is "release.yml can be started" 1 "$(grep -cx '  workflow_dispatch:' "$wf/release.yml")"
is "release.yml only builds tags" 1 "$(grep -c "if: github.ref_type == 'tag'" "$wf/release.yml")"

exit $((failed > 0))
