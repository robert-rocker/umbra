"""Masked secret/privacy scan. Usage: privacy_scan.py tree <repo>...  |  privacy_scan.py history <repo>
Prints category, location, masked match. Never prints a full value."""
import os, re, subprocess, sys
from collections import Counter

PATTERNS = {
    "aws-key": r"AKIA[0-9A-Z]{16}",
    "gh-token": r"gh[pousr]_[A-Za-z0-9]{30,}",
    "anthropic-key": r"sk-ant-[A-Za-z0-9_-]{20,}",
    "openai-key": r"sk-[A-Za-z0-9]{32,}",
    "google-key": r"AIza[0-9A-Za-z_-]{35}",
    "slack-token": r"xox[abpr]-[A-Za-z0-9-]{10,}",
    "private-key": r"-----BEGIN [A-Z ]*PRIVATE KEY-----",
    "jwt": r"eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}",
    "assign-secret": r"(?i)(api[_-]?key|secret|token|passw(or)?d)\s*[:=]\s*['\"][^'\"\s$]{8,}['\"]",
    "email": r"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}",
    "win-user-path": r"(?i)C:\\\\?Users\\\\?[A-Za-z0-9._-]+|/mnt/c/Users/[A-Za-z0-9._-]+",
    "home-path": r"/home/[a-z][a-z0-9_-]+",
    "internal-host": r"\b[a-z0-9-]+\.(internal|corp|local|lan|intra)\b",
    "ip": r"\b(10|172\.(1[6-9]|2\d|3[01])|192\.168)\.\d{1,3}\.\d{1,3}(\.\d{1,3})?\b",
    "work-marker": r"(?i)\b(confidential|internal use)\b",
}
# Work, employer and client names never live in this repository: the operator passes them at run
# time, separated by "|", in UM_PRIVACY_WORK_TERMS (for example from their private notes).
_work_terms = [t.strip() for t in os.environ.get("UM_PRIVACY_WORK_TERMS", "").split("|") if t.strip()]
if _work_terms:
    PATTERNS["work-term"] = r"(?i)\b(" + "|".join(re.escape(t) for t in _work_terms) + r")\b"
else:
    print("work-term: not checked (UM_PRIVACY_WORK_TERMS unset)", file=sys.stderr)
ALLOW_EMAIL = re.compile(r"(noreply|example\.(com|org)|users\.noreply\.github\.com|@anthropic\.com$|localhost)", re.I)
ALLOW_HOME = re.compile(r"/home/(user|me|runner|ubuntu|linuxbrew|\$|umbra|test|tester|dev)\b")

def mask(s):
    s = s.strip()
    return s[:3] + "…" + s[-2:] if len(s) > 7 else s[:2] + "…"

def scan(text, where, out):
    for n, line in enumerate(text.splitlines(), 1):
        for cat, pat in PATTERNS.items():
            for m in re.finditer(pat, line):
                v = m.group(0)
                if cat == "email" and ALLOW_EMAIL.search(v): continue
                if cat == "home-path" and ALLOW_HOME.match(v): continue
                out.append((cat, f"{where}:{n}", mask(v)))

mode, repos = sys.argv[1], sys.argv[2:]
out = []
if mode == "tree":
    for r in repos:
        files = subprocess.run(["git", "-C", r, "-c", "core.quotePath=false", "ls-files", "-z"], capture_output=True).stdout.decode().split("\0")
        for f in filter(None, files):
            try: t = open(f"{r}/{f}", encoding="utf-8").read()
            except Exception: continue
            scan(t, f"{r}/{f}", out)
else:
    r = repos[0]
    log = subprocess.run(["git", "-C", r, "log", "-p", "--all", "--format=COMMIT %H%n%an <%ae>%n%cn <%ce>%n%B"], capture_output=True).stdout.decode("utf-8", "replace")
    sha = "?"
    for n, line in enumerate(log.splitlines()):
        if line.startswith("COMMIT "): sha = line[7:15]; continue
        if line.startswith(("-", " ")) and not line.startswith("---"):  # removed/context lines still in history, but keep added only to avoid dupes
            if line.startswith(" "): continue
        before = len(out)
        scan(line, f"{r}@{sha}", out)
        for i in range(before, len(out)):
            c, w, v = out[i]; out[i] = (c, w.rsplit(":", 1)[0], v)
seen = set()
for row in out:
    if row in seen: continue
    seen.add(row); print("\t".join(row))
print("SUMMARY", dict(Counter(c for c, _, _ in seen)), file=sys.stderr)
