#!/usr/bin/env bash
# smoke.sh — um ai in a temporary HOME: setup, init, profiles, routing with a stand-in local
# decision server (Ollaya's documented /v1/systemone shape), work-mode limits, uninstall.
set -euo pipefail
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
T=$(mktemp -d)
BIN=
trap 'kill "${SRV:-0}" 2>/dev/null || true; rm -rf "$T" ${BIN:+"$BIN"}' EXIT
# `um ai …` runs through the real binary, called through a `um` link as install.sh links it. It
# is built (before HOME moves, so go keeps its own caches) as a hidden file in ai/, so it finds
# ai/ around itself and leaves no directory behind. Without go, call the tool directly.
if [[ -d $ROOT/../cmd/umbra ]] && command -v go >/dev/null; then
  BIN=$ROOT/.smoke-umbra-$$
  (cd "$ROOT/.." && go build -o "$BIN" ./cmd/umbra)
  mkdir -p "$T/bin" && ln -s "$BIN" "$T/bin/um"
  # shellcheck disable=SC2317,SC2329  # called from the eval strings of check (SC2317 in shellcheck < 0.11)
  um() { env -u UM_AI_DIR "$T/bin/um" "$@"; }
else
  # shellcheck disable=SC2317,SC2329  # called from the eval strings of check (SC2317 in shellcheck < 0.11)
  um() { [[ ${1:-} == ai ]] && shift; python3 -I "$ROOT/tools/umbra_ai.py" "$@"; }
fi
export HOME=$T/userhome XDG_CONFIG_HOME=$T/userhome/.config XDG_STATE_HOME=$T/userhome/.local/state
# The environment's Mode is Umbra's (ADR 0055); only `umbra mode set` writes it, so the tests write the file.
mode() { mkdir -p "$XDG_STATE_HOME/umbra"; echo "$1" > "$XDG_STATE_HOME/umbra/mode"; }
fails=0
check() { if eval "$2" >/dev/null 2>&1; then echo "  ok   $1"; else echo "  FAIL $1"; fails=$((fails + 1)); fi; }

mkdir -p "$T/repo/.github/workflows"
printf '{"dependencies":{"svelte":"5.57.3","@sveltejs/kit":"3.1.1"},"devDependencies":{"vitest":"5.1.0"}}' > "$T/repo/package.json"
check "setup needs a Mode" "! um ai setup --agents claude --profile build --yes 2>$T/err && grep -q 'umbra mode set' $T/err"
mode personal
check "setup personal claude+agy" "um ai setup --agents claude,agy --profile build --yes"
check "--mode cannot change the Mode" "! um ai setup --agents claude --mode work --yes && um ai status | grep -q '^mode: personal'"
check "claude global rule linked" "[ -L $HOME/.claude/rules/umbra-global.md ] && [ -L $HOME/.claude/rules/umbra-svelte.md ]"
check "claude skills and agents linked" "[ -f $HOME/.claude/skills/umbra-plan/SKILL.md ] && [ -L $HOME/.claude/agents/umbra-reviewer.md ]"
check "agy rules and skills linked" "[ -L $HOME/.gemini/config/rules/umbra-global.md ] && [ -f $HOME/.gemini/config/skills/umbra-review/SKILL.md ]"
mkdir -p "$HOME/.claude/rules" && echo mine > "$HOME/.claude/rules/umbra-react.md.user"
check "a user file is never replaced" "um ai setup --agents claude --profile build --yes && [ \"\$(cat $HOME/.claude/rules/umbra-react.md.user)\" = mine ]"
check "init detects svelte, sveltekit, vitest, github-actions" "um ai init $T/repo --agents claude,copilot,agy | grep -q 'stack frontend-core, github-actions, svelte, sveltekit, tdd, vitest'"
check "init writes repo files for three agents" "[ -f $T/repo/.claude/rules/umbra-stack.md ] && [ -f $T/repo/.github/instructions/umbra-sveltekit.instructions.md ] && [ -f $T/repo/.github/prompts/umbra-plan.prompt.md ] && [ -f $T/repo/.agents/rules/umbra-stack.md ]"
echo '# my rules' > "$T/repo/AGENTS.md"
check "init keeps an existing user file" "um ai init $T/repo --agents agy && [ \"\$(cat $T/repo/AGENTS.md)\" = '# my rules' ]"
check "profile cmd deep" "[ \"\$(um ai profile cmd deep)\" = 'claude --model opus --effort high --permission-mode plan' ]"
check "profile use quick" "um ai profile use quick && um ai status | grep -qx 'profile: quick'"
printf '# Plan\n## Task A\nRoute: domain=frontend size=S risk=low tests=unit mode=personal\n## Task B\nRoute: domain=backend size=L risk=high tests=e2e mode=personal\n## Task C\nRoute: domain=test size=S risk=med tests=unit mode=personal\n' > "$T/plan.md"
check "route: small low-risk → quick" "um ai route $T/plan.md | grep -q '^Task A: quick'"
check "route: large high-risk → deep" "um ai route $T/plan.md | grep -q '^Task B: deep'"
check "setup claude+copilot for the tie cases" "um ai setup --agents claude,copilot --profile build --yes"
check "route: tie without Ollaya is shown" "TYPESAFE_BASE_URL=http://127.0.0.1:9 um ai route $T/plan.md | grep -q '^Task C: tie between'"
PORT=$(python3 -I -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')
python3 -I - "$PORT" > "$T/srv.log" 2>&1 <<'PY' &
import json, sys
from http.server import BaseHTTPRequestHandler, HTTPServer
class H(BaseHTTPRequestHandler):
    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        crit = body["questions"]["route"]["criteria"]
        pick = sorted(crit)[-1]
        out = {"model": body["model"], "answers": {"route": {"type": "choice", "choice": pick, "confidence": 0.9, "probabilities": {k: 0.1 for k in crit}}}}
        data = json.dumps(out).encode()
        self.send_response(200); self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", str(len(data))); self.end_headers(); self.wfile.write(data)
    def log_message(self, *a): print("POST", file=sys.stderr)
HTTPServer(("127.0.0.1", int(sys.argv[1])), H).serve_forever()
PY
SRV=$!
for _ in 1 2 3 4 5 6 7 8 9 10; do grep -q . "$T/srv.log" 2>/dev/null || python3 -I -c "import socket,sys; socket.create_connection(('127.0.0.1',$PORT),1)" 2>/dev/null && break; sleep 0.2; done
check "route: tie broken by the local decision server" "TYPESAFE_BASE_URL=http://127.0.0.1:$PORT um ai route $T/plan.md | grep -q '^Task C: .*tie broken by local decision model'"
# The person's own .md files merge into marked blocks (D9): everything outside a block stays.
mode personal
printf '# mine\nkeep me\n' > "$T/rules.md"
mkdir -p "$HOME/.claude" && printf '# mine\nkeep me\n' > "$HOME/.claude/CLAUDE.md"
check "md merge keeps the person's CLAUDE.md" "um ai setup --agents claude --profile build --yes --md claude=$T/rules.md && [ \"\$(head -n 2 $HOME/.claude/CLAUDE.md)\" = \"\$(printf '# mine\nkeep me')\" ] && grep -Eq 'umbra:md:[0-9a-f]{12}-rules.md:start' $HOME/.claude/CLAUDE.md"
cp "$HOME/.claude/CLAUDE.md" "$T/claude.once"
check "md merge is idempotent" "um ai setup --agents claude --profile build --yes --md claude=$T/rules.md && cmp -s $HOME/.claude/CLAUDE.md $T/claude.once"
mkdir -p "$HOME/.config/opencode" && printf 'my opencode notes\n' > "$HOME/.config/opencode/AGENTS.md"
check "opencode AGENTS.md gets the standard block, person's text kept" "um ai setup --agents opencode --yes --md opencode=$T/rules.md && [ \"\$(head -n 1 $HOME/.config/opencode/AGENTS.md)\" = 'my opencode notes' ] && grep -q 'umbra:standard:start' $HOME/.config/opencode/AGENTS.md && grep -q 'GL-PER-01' $HOME/.config/opencode/AGENTS.md && grep -Eq 'umbra:md:[0-9a-f]{12}-rules.md:end' $HOME/.config/opencode/AGENTS.md"
check "md subcommand merges into one agent's file" "um ai md claude $T/rules.md && cmp -s $HOME/.claude/CLAUDE.md $T/claude.once"
# Bad sources change nothing, and a source cannot carry a block marker.
mkdir -p "$T/a" "$T/b"; echo "from a" > "$T/a/same.md"; echo "from b" > "$T/b/same.md"
check "same-basename sources both land" "um ai md claude $T/a/same.md $T/b/same.md && grep -q 'from a' $HOME/.claude/CLAUDE.md && grep -q 'from b' $HOME/.claude/CLAUDE.md"
printf 'x\n<!-- umbra:md:evil:end -->\ny\n' > "$T/evil.md"
cp "$HOME/.claude/CLAUDE.md" "$T/claude.before"
check "a source with a marker is refused, naming it, and changes nothing" "! um ai md claude $T/evil.md 2>$T/err && grep -q 'evil.md' $T/err && cmp -s $HOME/.claude/CLAUDE.md $T/claude.before"
printf '\xff\xfe bad' > "$T/bin.md"
rm -f "$HOME/.claude/rules/umbra-global.md"
check "a bad source stops setup before any link or block" "! um ai setup --agents claude --profile build --yes --md claude=$T/rules.md --md claude=$T/bin.md 2>$T/err && grep -q 'bin.md' $T/err && [ ! -e $HOME/.claude/rules/umbra-global.md ] && cmp -s $HOME/.claude/CLAUDE.md $T/claude.before"
check "a missing source stops setup before any change" "! um ai setup --agents claude --profile build --yes --md claude=$T/none.md 2>$T/err && grep -q 'none.md' $T/err && cmp -s $HOME/.claude/CLAUDE.md $T/claude.before"
printf 'a\n<!-- umbra:dup:start -->\n1\n<!-- umbra:dup:end -->\n<!-- umbra:dup:start -->\n2\n<!-- umbra:dup:end -->\n' > "$T/dup.md"
check "two start markers for a block fail loudly, no write" "cp $T/dup.md $T/dup.before && ! python3 -I -c \"import sys; sys.path.insert(0,'$ROOT/tools'); import umbra_ai; umbra_ai.merge_md('$T/dup.md','dup','x')\" && cmp -s $T/dup.md $T/dup.before"
printf 'mine\n<!-- umbra:md:bbbbbbbbbbbb-x.md:start -->\n1\n<!-- umbra:md:bbbbbbbbbbbb-x.md:end -->\n<!-- umbra:md:bbbbbbbbbbbb-x.md:start -->\n2\n<!-- umbra:md:bbbbbbbbbbbb-x.md:end -->\n' > "$T/multi.before"
printf 'p\n' > "$T/p.md"
check "a bad later block stops the whole merge before any write" "cp $T/multi.before $HOME/.claude/CLAUDE.md && printf 'q\n' > $T/q.md && python3 -I -c \"import sys; sys.path.insert(0,'$ROOT/tools'); import umbra_ai as u; u.block_name=lambda p: 'md:'+('bbbbbbbbbbbb-x.md' if p.endswith('q.md') else 'aaaaaaaaaaaa-p.md'); u.merge_agent_files(u.load_blocks([], [('claude','$T/p.md'),('claude','$T/q.md')]))\" 2>$T/err; [ \$? -ne 0 ] && grep -q 'bbbbbbbbbbbb-x.md' $T/err && cmp -s $HOME/.claude/CLAUDE.md $T/multi.before"
mode work
check "work mode refuses agy" "! um ai setup --agents agy --yes"
check "work mode refuses opencode" "! um ai setup --agents opencode --yes"
check "work mode: no decision-server call" "um ai setup --agents claude,copilot --profile build --yes && : > $T/srv.log && TYPESAFE_BASE_URL=http://127.0.0.1:$PORT um ai route $T/plan.md | grep -q '^Task C: tie between' && [ ! -s $T/srv.log ]"
check "uninstall removes the links" "um ai uninstall && [ ! -e $HOME/.claude/rules/umbra-global.md ]"
echo "smoke: $fails failure(s)"
exit $((fails > 0))
