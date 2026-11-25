# gopenstackclient

Go rewrite of python-openstackclient (core OSC, current APIs only:
identity v3, compute v2, network v2, image v2, volume v3, object store v1, common).

    go build -o openstack ./cmd/openstack

## Design
- `internal/spec`: CLI surface extracted from OSC (`tools/dump.py`, `tools/dumpg.py`,
  `tools/compact.py`) and openstacksdk resource attribute tables (`tools/dump_sdk.py`).
  `--help` output is byte-identical to OSC for all 548 commands.
- `internal/argparse`: argparse-compatible parser and help formatter (incl. osc_lib actions).
- `internal/output`: cliff formatters (table/value/json/yaml/csv/shell) + osc_lib columns.
- `internal/cloud`: clouds.yaml/secure.yaml/OS_* env, keystone v3 auth (password, token,
  app credential, totp, multifactor, admin_token/none, http_basic, OIDC password/client
  credentials/access token), catalog, endpoint versioning, microversions, --debug/--timing.
- `internal/app`: cliff-like dispatcher (partial command names, fuzzy suggestions, help,
  complete, interactive mode) and handler helpers (Find, List w/ pagination, SDK show).
- `internal/svc/<service>`: command handlers.

## Status
All 548 commands of the selected scope are implemented (`go run ./tools/coverage`).

Microversions: by default each request uses min(resource `_max_microversion` from the SDK
tables, server max), with the resource found by matching the request path against SDK
`base_path`, as openstacksdk does. Calls that OSC makes through legacy clients
(cinderclient, keystoneclient) or SDK helper methods send the same headers as those
clients do.

### Deliberate shortcuts / known differences
- No nova-network fallback (neutron only); no identity v2, image v1, volume v2, no plugins.
- Auth: no websso / OIDC authorization code / SAML / Kerberos plugins.
- No image signing (`--sign-key-path`).
- `interactive` mode is a simple line REPL (no cmd2 features).
- `configuration show` prints the resolved Go config, not the full os-client-config dict.
- `module list` reports the Go client version (and the Go version with `--all`).
- `project cleanup` reimplements openstacksdk's cleanup for the core services only
  (servers, images, backups, snapshots, volumes, floating IPs, routers, ports, subnets,
  networks, security groups, containers); the `--created-before`/`--updated-before`
  filters compare timestamps client-side.
- Nested dicts built by the client (rather than returned by the server) may be printed
  in sorted key order where Python uses insertion order.

## Testing against python-openstackclient
`tools/fakeapi/fake.py` is a fake OpenStack API; `compare.sh PY_OPENSTACK GO_OPENSTACK
cases/x.txt` runs each command with both clients and diffs stdout/stderr/rc and the HTTP
requests sent (method, path, query, body, microversion headers). Cases exist for
identity, compute, network, image, volume, object and common commands; the remaining
failures are fake-server artifacts (e.g. responses missing fields that OSC then crashes
on), non-determinism in OSC (set ordering), missing oauthlib in the test venv, or the
shortcuts listed above.

    PIDFILE=/tmp/fake.pid tools/fakeapi/restart.sh
    tools/fakeapi/compare.sh /path/to/venv/bin/openstack ./openstack tools/fakeapi/cases/identity1.txt
