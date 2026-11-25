"""A tiny fake OpenStack API used to compare python-openstackclient and
gopenstackclient behaviour (outputs and the HTTP requests they send).

    python3 tools/fakeapi/fake.py 8999 tools/fakeapi/fixtures.json

Endpoints:
  POST /__reset      reset state to fixtures, clear request log
  GET  /__log        JSON list of recorded requests

Every service lives under /<service>/... . Collections are handled
generically: POST creates, GET lists (with equality filtering on query
parameters that match attributes), GET/PUT/PATCH/DELETE on items.
"""
import copy
import json
import re
import sys
import threading
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 8999
FIXTURES = json.load(open(sys.argv[2])) if len(sys.argv) > 2 else {}
BASE = f"http://127.0.0.1:{PORT}"
PROJECT = "a0000000000000000000000000000001"
USER = "u0000000000000000000000000000001"

lock = threading.Lock()
state = {}
log = []
counter = [0]

IRREGULAR = {
    "policies": "policy", "identity_providers": "identity_provider",
    "service_providers": "service_provider", "mappings": "mapping",
    "addresses": "address", "aliases": "alias", "statuses": "status",
    "os-availability-zone": "availabilityZoneInfo", "qos-specs": "qos_specs",
    "os-keypairs": "keypair", "os-aggregates": "aggregate", "os-hypervisors": "hypervisor",
    "os-server-groups": "server_group", "os-services": "service", "os-volume-transfer": "transfer",
    "os-volume_attachments": "volumeAttachment", "os-instance-actions": "instanceAction",
    "os-simple-tenant-usage": "tenant_usage", "os-migrations": "migration",
    "os-interface": "interfaceAttachment", "os-agents": "agent", "os-hosts": "host",
    "types": "volume_type", "group_types": "group_type", "messages": "message",
    "backups": "backup", "snapshots": "snapshot", "group_snapshots": "group_snapshot",
    "cgsnapshots": "cgsnapshot", "consistencygroups": "consistencygroup",
    "flavors": "flavor", "metadefs": "metadef", "tasks": "task",
}


def singular(name):
    if name in IRREGULAR:
        return IRREGULAR[name]
    if name.endswith("ies"):
        return name[:-3] + "y"
    if name.endswith("s"):
        return name[:-1]
    return name


def new_id():
    counter[0] += 1
    return "f%031x" % counter[0]


def reset():
    with lock:
        state.clear()
        state.update(copy.deepcopy(FIXTURES.get("collections", {})))
        log.clear()
        counter[0] = 0


def versions(service):
    host = BASE
    docs = {
        "identity": {"versions": {"values": [{"id": "v3.14", "status": "stable", "updated": "2020-04-07T00:00:00Z", "links": [{"rel": "self", "href": f"{host}/identity/v3/"}], "media-types": [{"base": "application/json", "type": "application/vnd.openstack.identity-v3+json"}]}]}},
        "compute": {"versions": [{"id": "v2.1", "status": "CURRENT", "version": "2.96", "min_version": "2.1", "updated": "2013-07-23T11:33:21Z", "links": [{"rel": "self", "href": f"{host}/compute/v2.1/"}]}]},
        "network": {"versions": [{"id": "v2.0", "status": "CURRENT", "links": [{"rel": "self", "href": f"{host}/network/v2.0/"}]}]},
        "image": {"versions": [{"id": "v2.17", "status": "CURRENT", "links": [{"rel": "self", "href": f"{host}/image/v2/"}]}]},
        "volume": {"versions": [{"id": "v3.0", "status": "CURRENT", "version": "3.71", "min_version": "3.0", "updated": "2023-08-31T00:00:00Z", "links": [{"rel": "self", "href": f"{host}/volume/v3/"}]}]},
    }
    return docs.get(service)


def catalog():
    def ep(t, name, url):
        return {"type": t, "name": name, "id": new_id(), "endpoints": [
            {"id": new_id(), "interface": i, "region": "RegionOne", "region_id": "RegionOne", "url": url}
            for i in ("public", "internal", "admin")]}
    return [
        ep("identity", "keystone", f"{BASE}/identity"),
        ep("compute", "nova", f"{BASE}/compute/v2.1"),
        ep("network", "neutron", f"{BASE}/network"),
        ep("image", "glance", f"{BASE}/image"),
        ep("block-storage", "cinder", f"{BASE}/volume/v3/{PROJECT}"),
        ep("volumev3", "cinderv3", f"{BASE}/volume/v3/{PROJECT}"),
        ep("object-store", "swift", f"{BASE}/object/v1/AUTH_{PROJECT}"),
    ]


def token_body():
    return {"token": {
        "methods": ["password"], "expires_at": "2099-01-01T00:00:00.000000Z", "issued_at": "2026-01-01T00:00:00.000000Z",
        "audit_ids": ["audit"], "is_domain": False,
        "user": {"id": USER, "name": "admin", "domain": {"id": "default", "name": "Default"}, "password_expires_at": None},
        "project": {"id": PROJECT, "name": "admin", "domain": {"id": "default", "name": "Default"}},
        "roles": [{"id": "r0000000000000000000000000000001", "name": "admin"}],
        "catalog": catalog(),
    }}


ACTIONS = re.compile(r"/(action|os-volume_attachments/.*|remote-consoles|os-instance-actions.*)$")


class H(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *a):
        pass

    def send(self, code, body=None, headers=None):
        data = b""
        if body is not None:
            data = json.dumps(body).encode() if not isinstance(body, bytes) else body
        self.send_response(code)
        for k, v in (headers or {}).items():
            self.send_header(k, v)
        if body is not None and not isinstance(body, bytes):
            self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.send_header("X-Openstack-Request-Id", "req-fake")
        self.end_headers()
        self.wfile.write(data)

    def body(self):
        n = int(self.headers.get("Content-Length") or 0)
        raw = self.rfile.read(n) if n else b""
        if not raw:
            return None, raw
        try:
            return json.loads(raw), raw
        except Exception:
            return None, raw

    def handle_any(self, method):
        u = urllib.parse.urlsplit(self.path)
        path = u.path.rstrip("/") or "/"
        q = urllib.parse.parse_qs(u.query, keep_blank_values=True)
        body, raw = self.body()
        if path == "/__reset":
            reset()
            return self.send(200, {})
        if path == "/__log":
            return self.send(200, log)
        hdrs = {k: v for k, v in self.headers.items() if k.lower() in ("openstack-api-version", "x-openstack-nova-api-version", "content-type", "x-container-meta-foo", "x-object-meta-foo")}
        entry = {"method": method, "path": path, "query": sorted((k, v) for k, vs in q.items() for v in vs), "body": body if body is not None else (raw.decode(errors="replace") if raw else None), "headers": hdrs}
        if not (method == "POST" and path.endswith("/auth/tokens")):
            with lock:
                log.append(entry)
        parts = path.strip("/").split("/")
        service = parts[0] if parts else ""
        # version discovery
        if method == "GET" and len(parts) == 1 and versions(service):
            return self.send(300 if service != "identity" else 300, versions(service))
        if method == "GET" and len(parts) == 2 and parts[1] in ("v3", "v2.1", "v2.0", "v2"):
            v = versions(service)
            if v:
                vv = v["versions"]["values"][0] if isinstance(v["versions"], dict) else v["versions"][0]
                return self.send(200, {"version": vv})
        if service == "identity" and path.endswith("/auth/tokens"):
            if method == "POST":
                return self.send(201, token_body(), {"X-Subject-Token": "faketoken"})
            if method == "GET":
                return self.send(200, token_body(), {"X-Subject-Token": "faketoken"})
            return self.send(204)
        special = FIXTURES.get("special", {}).get(f"{method} {path}")
        if special is not None:
            return self.send(special.get("status", 200), special.get("body"))
        return self.crud(method, parts, q, body)

    def crud(self, method, parts, q, body):
        # strip service + version (+ project for volume/object)
        rest = parts[1:]
        if rest and re.match(r"^v\d", rest[0]):
            rest = rest[1:]
        if parts[0] == "volume" and rest and rest[0] == PROJECT:
            rest = rest[1:]
        if parts[0] == "object":
            rest = rest[1:] if rest and rest[0].startswith("AUTH_") else rest
            return self.objects(method, rest, q, body)
        key = "/".join(parts[:1] + rest)
        with lock:
            # collection?
            if key in state or (method == "POST" and not ACTIONS.search("/" + "/".join(rest))):
                if method == "GET":
                    coll = state.get(key, [])
                    items = [i for i in coll if self.match(i, q)]
                    name = rest[-1] if rest else ""
                    lk = FIXTURES.get("list_keys", {}).get(name, name.replace("os-", "").replace("-", "_"))
                    if name in ("detail",):
                        lk = FIXTURES.get("list_keys", {}).get(rest[-2], rest[-2])
                    return self.send(200, {lk: items})
                if method == "POST":
                    name = rest[-1] if rest else ""
                    sk = FIXTURES.get("keys", {}).get(name, singular(name.replace("os-", "")))
                    obj = (body or {}).get(sk, body or {})
                    if not isinstance(obj, dict):
                        obj = {"value": obj}
                    obj = dict(obj)
                    obj.setdefault("id", new_id())
                    for k, v in FIXTURES.get("defaults", {}).get(name, {}).items():
                        obj.setdefault(k, v)
                    state.setdefault(key, []).append(obj)
                    if parts[0] in FIXTURES.get("unwrapped", []):
                        return self.send(201, obj)
                    return self.send(201 if parts[0] != "compute" else 202, {sk: obj})
            # item
            if len(rest) >= 2:
                ckey = "/".join(parts[:1] + rest[:-1])
                coll = state.get(ckey)
                if coll is None and rest[-2] == "detail":
                    pass
                if coll is not None:
                    name = rest[-2]
                    sk = FIXTURES.get("keys", {}).get(name, singular(name.replace("os-", "")))
                    for i, it in enumerate(coll):
                        if str(it.get("id")) == rest[-1] or (name in FIXTURES.get("name_keyed", []) and it.get("name") == rest[-1]):
                            wrap = (lambda o: o) if parts[0] in FIXTURES.get("unwrapped", []) else (lambda o: {sk: o})
                            if method in ("GET", "HEAD"):
                                return self.send(200, wrap(it))
                            if method in ("PUT", "PATCH"):
                                upd = (body or {}).get(sk, body) if isinstance(body, dict) else None
                                if isinstance(upd, dict):
                                    it.update(upd)
                                elif isinstance(body, list):
                                    pass
                                return self.send(200, wrap(it))
                            if method == "DELETE":
                                coll.pop(i)
                                return self.send(204)
                    if method in ("PUT",) and name in FIXTURES.get("put_creates", []):
                        obj = {"id": rest[-1]}
                        coll.append(obj)
                        return self.send(201, {sk: obj})
                    return self.send(404, {"itemNotFound": {"code": 404, "message": f"{sk} {rest[-1]} could not be found."}})
        if method in ("PUT", "DELETE", "HEAD"):
            return self.send(204)
        if method == "POST":
            return self.send(202, {} if FIXTURES.get("empty_202") else None)
        return self.send(404, {"error": {"code": 404, "message": "Not found: /" + "/".join(parts), "title": "Not Found"}})

    def match(self, item, q):
        for k, vs in q.items():
            if k in ("limit", "marker", "sort_key", "sort_dir", "fields", "sort", "all_tenants", "all_projects", "detailed"):
                continue
            if k not in item:
                continue
            v = item[k]
            sv = json.dumps(v) if isinstance(v, bool) else str(v)
            if not any(x == sv or x.lower() == sv.lower() for x in vs):
                return False
        return True

    def objects(self, method, rest, q, body):
        st = state.setdefault("__objects", {})
        if not rest:
            if method in ("GET",):
                return self.send(200, [{"name": n, "count": len(o), "bytes": sum(len(x) for x in o.values())} for n, o in sorted(st.items())])
            return self.send(204, None, {"X-Account-Container-Count": str(len(st)), "X-Account-Object-Count": "0", "X-Account-Bytes-Used": "0"})
        cont = rest[0]
        if len(rest) == 1:
            if method == "PUT":
                st.setdefault(cont, {})
                return self.send(201)
            if method == "DELETE":
                st.pop(cont, None)
                return self.send(204)
            if cont not in st:
                return self.send(404, b"Not Found")
            if method == "GET":
                return self.send(200, [{"name": n, "bytes": len(d), "hash": "d41d8cd98f00b204e9800998ecf8427e", "content_type": "application/octet-stream", "last_modified": "2026-01-01T00:00:00.000000"} for n, d in sorted(st[cont].items())])
            return self.send(204, None, {"X-Container-Object-Count": str(len(st[cont])), "X-Container-Bytes-Used": "0"})
        obj = "/".join(rest[1:])
        if method == "PUT":
            st.setdefault(cont, {})[obj] = b""
            return self.send(201, None, {"Etag": "d41d8cd98f00b204e9800998ecf8427e"})
        if method == "DELETE":
            st.get(cont, {}).pop(obj, None)
            return self.send(204)
        if obj not in st.get(cont, {}):
            return self.send(404, b"Not Found")
        return self.send(200, b"", {"Content-Type": "application/octet-stream", "Etag": "d41d8cd98f00b204e9800998ecf8427e", "Last-Modified": "Thu, 01 Jan 2026 00:00:00 GMT"})

    def do_GET(self):
        self.handle_any("GET")

    def do_POST(self):
        self.handle_any("POST")

    def do_PUT(self):
        self.handle_any("PUT")

    def do_PATCH(self):
        self.handle_any("PATCH")

    def do_DELETE(self):
        self.handle_any("DELETE")

    def do_HEAD(self):
        self.handle_any("HEAD")


if __name__ == "__main__":
    reset()
    ThreadingHTTPServer(("127.0.0.1", PORT), H).serve_forever()
