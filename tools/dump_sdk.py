"""Dump openstacksdk resource attribute definitions (attr -> server key)."""
import importlib, inspect, json, pkgutil, sys
from openstack import resource, fields

out = {}
for svc, pkg in [("compute", "openstack.compute.v2"), ("network", "openstack.network.v2"),
                 ("image", "openstack.image.v2"), ("volume", "openstack.block_storage.v3"),
                 ("identity", "openstack.identity.v3"), ("object", "openstack.object_store.v1")]:
    p = importlib.import_module(pkg)
    for m in pkgutil.iter_modules(p.__path__):
        if m.name.startswith("_"):
            continue
        mod = importlib.import_module(f"{pkg}.{m.name}")
        for name, cls in inspect.getmembers(mod, inspect.isclass):
            if not issubclass(cls, resource.Resource) or cls.__module__ != mod.__name__:
                continue
            comps = {}
            for attr, comp in cls._attributes_iterator((fields.Body, fields.Computed)):
                comps.setdefault(attr, comp)
            try:
                order = list(cls().to_dict(body=True, headers=False, computed=True).keys())
            except Exception:
                order = list(comps)
            attrs = []
            for attr in order + [a for a in comps if a not in order]:
                comp = comps.get(attr)
                if comp is None:
                    continue
                d = comp.default
                try:
                    json.dumps(d)
                except TypeError:
                    d = None
                typ = getattr(comp, "type", None)
                tname = getattr(typ, "__name__", None) if typ is not None else None
                attrs.append([attr, comp.name, type(comp).__name__[0], d, bool(getattr(comp, "alternate_id", False)),
                              getattr(comp, "alias", None), getattr(comp, "aka", None), tname])
            out[f"{svc}.{name}"] = {"attrs": attrs, "unknown": bool(getattr(cls, "_allow_unknown_attrs_in_body", False)),
                                    "base_path": getattr(cls, "base_path", ""), "key": getattr(cls, "resource_key", None),
                                    "keys": getattr(cls, "resources_key", None),
                                    "max_mv": getattr(cls, "_max_microversion", None)}
json.dump(out, sys.stdout, separators=(",", ":"), sort_keys=True)
