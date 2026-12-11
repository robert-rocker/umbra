#!/usr/bin/env python3
"""Check the contract draft: both schemas are valid JSON Schema, the example manifests and the
sample session validate, and a few manifests and messages that must fail do fail."""
import json, pathlib, sys, tomllib
from jsonschema import Draft202012Validator as V

here = pathlib.Path(__file__).parent
manifest = json.loads((here / "schema/manifest.v1.json").read_text())
messages = json.loads((here / "schema/messages.v1.json").read_text())
V.check_schema(manifest); V.check_schema(messages)
vm, vs = V(manifest), V(messages)
fails = 0

def expect(ok, what, errs):
    global fails
    if bool(ok) != (not errs):
        fails += 1
        print("FAIL", what, [e.message for e in errs][:2])
    else:
        print("ok  ", what)

for f in sorted((here / "examples").glob("*.toml")):
    expect(True, f.name, list(vm.iter_errors(tomllib.loads(f.read_text()))))
for i, line in enumerate((here / "examples/session.jsonl").read_text().splitlines(), 1):
    expect(True, f"session line {i}", list(vs.iter_errors(json.loads(line))))

hello = tomllib.loads((here / "examples/hello.plugin.toml").read_text())
bad = {
    "contract 2": {**hello, "contract": 2},
    "unknown capability": {**hello, "capabilities": {"tty": True}},
    "summary without es": {**hello, "summary": {"en": "x"}},
    "upper-case name": {**hello, "name": "Hello"},
    "proc_spawn with a path": {**hello, "capabilities": {"proc_spawn": ["/bin/sh"]}},
}
for what, m in bad.items():
    expect(False, "rejects " + what, list(vm.iter_errors(m)))
for what, msg in {
    "unknown op": {"type": "host.call", "id": 1, "op": "fs.chmod"},
    "exit code 200": {"type": "result", "code": 200},
    "invoke without ctx": {"type": "invoke", "contract": 1, "run_id": "r", "command": "x", "flags": {}, "args": []},
}.items():
    expect(False, "rejects " + what, list(vs.iter_errors(msg)))
print(f"{fails} failures"); sys.exit(1 if fails else 0)
