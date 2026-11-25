"""Compact dumped argparse specs into the JSON embedded in the Go binary.

Usage:
  python -I tools/dump.py > /tmp/cmds.json
  python -I tools/dumpg.py tools > /tmp/globals.json
  python3 tools/compact.py /tmp/cmds.json /tmp/globals.json internal/spec
"""
import json, sys

FMT = {"formatter", "columns", "quote_mode", "noindent", "max_width", "fit_width",
       "print_empty", "sort_columns", "sort_direction", "variables", "prefix"}

def is_fmt(a):
    if a["dest"] not in FMT:
        return False
    if a["dest"] == "prefix":
        return (a.get("help") or "").startswith("add a prefix")
    return True


def clean(a):
    out = {k: v for k, v in a.items() if v not in (None, [], False, "") or k in ("default",)}
    if out.get("default") is None:
        out.pop("default", None)
    if out.get("kind") == "_StoreAction":
        out.pop("kind")
    return out

cmds = json.load(open(sys.argv[1]))
res = []
for name, c in sorted(cmds.items()):
    acts = [clean(a) for a in c["actions"] if not is_fmt(a)]
    mx = [m for m in c["mutex"] if not set(m["dests"]) & FMT]
    res.append(dict(name=name, kind=c["kind"], group=c["group"].replace("openstack.", ""),
                    module=c["module"], description=c["description"], actions=acts, mutex=mx))
json.dump(res, open(sys.argv[3] + "/commands.json", "w"), separators=(",", ":"))
g = json.load(open(sys.argv[2]))
g["actions"] = [clean(a) for a in g["actions"]]
json.dump(g, open(sys.argv[3] + "/globals.json", "w"), separators=(",", ":"))
