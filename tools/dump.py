import argparse, json, sys, inspect
from importlib.metadata import entry_points
from unittest import mock

GROUPS = ["openstack.cli", "openstack.common", "openstack.compute.v2", "openstack.identity.v3",
          "openstack.image.v2", "openstack.network.v2", "openstack.object_store.v1", "openstack.volume.v3"]

def dump_actions(parser):
    out = []
    for a in parser._actions:
        if isinstance(a, argparse._HelpAction):
            continue
        kind = type(a).__name__
        d = dict(opts=list(a.option_strings), dest=a.dest, kind=kind,
                 nargs=a.nargs if not isinstance(a.nargs, int) else a.nargs,
                 metavar=a.metavar if not isinstance(a.metavar, tuple) else list(a.metavar),
                 help=(a.help if a.help != argparse.SUPPRESS else "==SUPPRESS=="),
                 choices=list(a.choices) if a.choices and not isinstance(a.choices, dict) else None,
                 required=a.required)
        try:
            json.dumps(a.default); d["default"] = a.default
        except TypeError:
            d["default"] = repr(a.default)
        if kind in ("_StoreConstAction", "_AppendConstAction", "_StoreTrueAction", "_StoreFalseAction"):
            try: json.dumps(a.const); d["const"] = a.const
            except TypeError: d["const"] = repr(a.const)
        if a.type is not None:
            d["type"] = getattr(a.type, "__name__", type(a.type).__name__)
            if hasattr(a.type, "required_keys"):
                d["required_keys"] = list(getattr(a.type, "required_keys", []) or [])
                d["optional_keys"] = list(getattr(a.type, "optional_keys", []) or [])
        if kind.endswith("MultiKeyValueAction") or "KeyValue" in kind:
            d["required_keys"] = list(getattr(a, "required_keys", []) or [])
            d["optional_keys"] = list(getattr(a, "optional_keys", []) or [])
        # mutually exclusive groups
        out.append(d)
    groups = []
    for g in parser._mutually_exclusive_groups:
        groups.append(dict(required=g.required, dests=[a.dest for a in g._group_actions]))
    return out, groups

def main():
    app = mock.MagicMock()
    app.client_manager = mock.MagicMock()
    res = {}
    for g in GROUPS:
        for ep in entry_points(group=g):
            name = ep.name.replace("_", " ")
            try:
                cls = ep.load()
                cmd = cls(app, None)
                p = cmd.get_parser("openstack " + name)
                acts, mx = dump_actions(p)
                bases = [b.__name__ for b in cls.__mro__]
                kind = "lister" if "Lister" in bases else "show" if "ShowOne" in bases else "command"
                res[name] = dict(group=g, module=cls.__module__, cls=cls.__name__, kind=kind,
                                 description=p.description or "", actions=acts, mutex=mx,
                                 file=inspect.getsourcefile(cls))
            except Exception as e:
                print("FAIL", name, e, file=sys.stderr)
    json.dump(res, sys.stdout, indent=1, sort_keys=True)

if __name__ == '__main__':
    main()
