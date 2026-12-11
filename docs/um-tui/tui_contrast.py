"""Contrast of every text role the TUI uses, truecolor and ANSI-16 fallback, per variant.
Reads brand/tokens/umbra.json only. Usage: python3 -I docs/um-tui/tui_contrast.py brand/tokens/umbra.json"""
import json, sys
T = json.load(open(sys.argv[1])); P = {k: v["value"] for k, v in T["palette"].items()}; O = T["ansiOrder"]
def lum(h):
    f = lambda x: x/12.92 if x <= 0.04045 else ((x+0.055)/1.055)**2.4
    r, g, b = (f(int(h[i:i+2], 16)/255) for i in (1, 3, 5)); return .2126*r+.7152*g+.0722*b
def ratio(a, b):
    x, y = sorted((lum(a), lum(b)), reverse=True); return (x+.05)/(y+.05)
SLOT = {"fg": "default (SGR 39)", "fgMuted": "white (7)", "accent": "blue (4) + bold", "accent2": "magenta (5)",
        "info": "cyan (6)", "warn": "yellow (3)", "ok": "green (2)", "error": "red (1)", "link": "blue (4)"}
fails = 0
print("| variant | role | truecolor | on bg | on surface | ANSI-16 slot | on bg | on surface |")
print("|---|---|---|---:|---:|---|---:|---:|")
for name, v in T["variants"].items():
    R = {r: P[p] for r, p in v["roles"].items()}
    s = {n: v["ansi"]["normal"][i] for i, n in enumerate(O)}
    hexof = {"fg": R["fg"], "fgMuted": s["white"], "accent": s["blue"], "accent2": s["magenta"], "info": s["cyan"],
             "warn": s["yellow"], "ok": s["green"], "error": s["red"], "link": s["blue"]}
    for r in SLOT:
        vals = [ratio(R[r], R["bg"]), ratio(R[r], R["surface"]), ratio(hexof[r], R["bg"]), ratio(hexof[r], R["surface"])]
        fails += sum(round(x, 2) < 4.5 for x in vals)
        print(f"| {name} | {r} | `{R[r]}` | {vals[0]:.2f} | {vals[1]:.2f} | {SLOT[r]} `{hexof[r]}` | {vals[2]:.2f} | {vals[3]:.2f} |")
    sel = ratio(R["fg"], R["selection"]); fails += round(sel, 2) < 4.5
    print(f"| {name} | fg on selection | `{R['fg']}` on `{R['selection']}` | {sel:.2f} | | reverse video (SGR 7): fg on bg | {ratio(R['fg'], R['bg']):.2f} | |")
    cur = ratio(R["cursor"], R["bg"]); fails += round(cur, 2) < 3.0
    print(f"| {name} | cursor (3:1) | `{R['cursor']}` | {cur:.2f} | | terminal's own | | |")
print(f"\nbelow target: {fails}")
sys.exit(1 if fails else 0)
