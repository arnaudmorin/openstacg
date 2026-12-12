# openstacg

A fast OpenStack command line client written in Go, a single static binary named `openstacg`.

It keeps the command names and main flags of python-openstackclient
(`openstacg server list --long -f json` works like `openstack server list --long -f json`), but talks to the APIs directly, following
the [api-ref](https://docs.openstack.org/api-ref/) of each service, and prints the API field names.

Each push to `master` publishes a release (`0.1.<build number>`) with binaries for Linux and macOS
(amd64, arm64):

    curl -Lo openstacg https://github.com/arnaudmorin/openstacg/releases/latest/download/openstacg
    chmod +x openstacg

Or install it with Go (1.26 or later), into `$GOBIN`, else `$(go env GOPATH)/bin`:

    go install github.com/arnaudmorin/openstacg/cmd/openstacg@latest

Or build from sources:

    make            # builds bin/openstacg
    make install    # installs to the Go bin directory ($GOBIN, else $(go env GOPATH)/bin)

Services: identity v3, compute v2.1, network v2.0 (with BGP, BGP VPN, FWaaS v2, VPNaaS, SFC, TaaS and
logging), image v2, block storage v3, workflow v2 (mistral), load-balancer v2 (octavia), key-manager
v1 (barbican), placement, bare metal v1 (ironic), shared file systems v2 (manila), DNS v2
(designate), plus quotas, limits, availability zones and versions. Each service follows its
api-ref; what is left out is listed below.
`openstacg --help` lists the commands, `openstacg help <command>` shows one. Command words can be
abbreviated (`openstacg ser li`).

## What is different from python-openstackclient

- **Token cache.** The keystone token is reused until it expires, so most commands do a single API
  call. It is kept in the Linux kernel keyring, in memory only; the catalog that comes with it goes to
  `~/.cache/openstacg/` (mode 0600). Without a usable keyring (macOS, most containers), the token is
  in that file too. A 401 drops the cache and authenticates again. Disable with `--no-cache` or
  `OS_TOKEN_CACHE=0`. `token revoke` and `user password set` drop it, `lock` drops those of all clouds.
- **No useless round-trips.** IDs are used as-is (no "does it exist" GET); names cost one filtered
  list call. The current project, user and domains are read from the token, so `--project demo`
  needs no keystone call. Neutron lists request only the shown columns (`fields=`). `server list`
  only fetches the images it shows, and reads flavors from the server. `token issue` and
  `catalog list` make no call at all. Use `--timing` to see each call.
- **Microversions.** Microversioned services (compute, block storage, placement, key manager, bare
  metal) are always asked for the `latest` microversion: no version discovery, no negotiation, no
  per-command checks. A cloud too old for a feature answers with its own error.
  `--os-compute-api-version` / `--os-volume-api-version` are ignored. Manila has no `latest`: its
  maximum microversion is read once and kept with the cached token.
- **Output.** `-f table|json|yaml|value`, `-c <column>`, `--sort-column`. Tables are colored on a
  terminal (status values too) and fit the terminal width; `--color never|always` or `NO_COLOR`.
  Values are printed as JSON types (`true`, `null` → empty), not Python repr. List commands take
  `--watch [N]` to refresh the list every N seconds (default 1), like `watch`.
- Global flags (`--os-*`, `--debug`, `--timing`) can be put anywhere on the line.
- Mistral: input, params and env values are sent as JSON objects (per the api-ref), given inline or
  as a JSON/YAML file. `event trigger update` is added (in the api-ref, missing from
  python-mistralclient).
- Octavia: `loadbalancer member batch update` covers the batch member API; quota keys use the
  api-ref names (`loadbalancer`, `healthmonitor`). Barbican: refs are hrefs, UUIDs or names;
  `secret get --file` writes the payload with mode 0600. Placement: providers can be given by name.
- Ironic: `baremetal node set/unset` and the other set/unset commands send one JSON Patch;
  `key=value` values are decoded as JSON when they are valid JSON (`--driver-info ipmi_port=623` sends a
  number), like ironicclient. Steps, config drives and rules are given inline as JSON or as a JSON/YAML
  file. `--wait` takes no timeout. `node indicator`, `node vmedia`, `node children list`, runbooks,
  shards and inspection rules are added (in the api-ref, missing from python-ironicclient or only in
  recent ones).
- Manila: `share resize` extends or shrinks; `--force` on deletes uses the force-delete action;
  `set --status` resets the status (admin). Metadata is `--property`. `share export location
  set/unset`, share network subnet metadata, QoS types, resource locks, transfers and backups are
  covered.
- Designate: zone and recordset names may omit the final dot, and recordset names may be relative to
  the zone (`www`, `@`), like designateclient. `--all-projects`, `--sudo-project-id`,
  `--edit-managed`, `--hard-delete` and `--delete-shares` send the matching headers. `zone create/set`,
  `recordset create/set/delete` take `--wait`. `zone nameserver list`, `zone pool move`, `dns pool
  list/show` and `dns limit list` are added.
- **Console.** `console connect <server>` attaches the terminal to the serial console (falls back
  to noVNC when the serial console is not enabled, or `--novnc`); on noVNC the text drawn on screen is
  recognized and mirrored. `console screenshot <server> [--type 'root\r'] [--wait 3s]` prints the
  noVNC screen as text. Both also take a console URL. "Ctrl+[ d" disconnects. Ported from
  [osconsole](https://github.com/arnaudmorin/osconsole).

## Auth plugins

An auth type that openstacg does not know (`--os-auth-type foo`, `auth_type: foo`) is delegated to
an `openstacg-auth-foo` program found in `PATH` (the type may only hold letters, digits, `-` and
`_`). `auth_url` is required. The program gets the configuration as JSON on stdin:

```json
{"auth_type": "foo", "auth": {"auth_url": "...", "project_name": "...", "...": "..."},
 "region_name": "RegionOne", "interface": "public", "verify": true}
```

`region_name`, `interface`, `cacert`, `cert` and `key` are only there when set. `auth` holds every
key of the cloud's `auth` section or, when no cloud is used, the auth `OS_*` variables plus any
other `OS_*` variable (lower-cased, without `OS_`), except the settings above and the
`*_api_version` and `*_endpoint_override` ones. The program prints a scoped token on stdout, and can
talk to the user on stderr (or `/dev/tty`):

```json
{"token": "<X-Subject-Token>", "body": {"token": {"...": "the /v3/auth/tokens response"}},
 "headers": {"Authorization": "Bearer ..."}, "expires_at": "2026-01-01T00:00:00Z"}
```

`headers` are sent with every request, next to `X-Auth-Token`, and hidden by `--debug`.
`expires_at` is optional; it shortens the token's lifetime when the headers expire first. The token
and the headers are cached in the keyring, like any token.

## Web UI

`openstacg web` (or `openstacg --web`) authenticates, then serves a web UI on a random port of
127.0.0.1 and opens it in the browser (`--no-browser` only prints the URL, `--port` picks the
port). The URL carries a random token, traded for a cookie on the first visit; the keystone token
never leaves openstacg. The UI lists and manages the main resources (servers, images, volumes,
networks, load balancers, DNS...) and runs any other command from a form built from its flags
(Ctrl+K). Lists, flavors, images and networks are loaded in the background, so forms open filled
in, and resources in a transient state are refreshed until they settle. Each form shows the
equivalent command line, and the Activity panel lists what ran. Stop it with Ctrl+C.

## Shell completion

`openstacg complete <shell>` prints the completion script for bash, zsh or fish. It completes
command words, flags and flag values (e.g. `-f table|json|yaml|value`), with descriptions in zsh
and fish; it never calls an API.

bash, in `~/.bashrc`:

    source <(openstacg complete bash)

zsh, in `~/.zshrc` after `compinit`:

    source <(openstacg complete zsh)

or install it in your `fpath`: `openstacg complete zsh > "${fpath[1]}/_openstacg"`.

fish:

    openstacg complete fish > ~/.config/fish/completions/openstacg.fish

To use a short `o` alias with completion in bash:

    alias o=openstacg
    source <(openstacg complete bash)
    complete -o default -F _openstacg o

## Dropped

Federation (identity providers, mappings, protocols, service providers, SAML), OAuth consumers and
tokens, EC2 credentials, ironic chassis and agent APIs (lookup, heartbeat), `baremetal create` from a
file, config drives built from a directory, manila's deprecated `os-share-manage` and `access_list`
APIs, registered limits, glance metadefs, object store,
`project cleanup`, `module list`, the interactive mode (see the web UI), `--extra-property`, image signing,
deprecated or removed APIs (nova-network proxies, `compute agent *`, `compute host *`, `hypervisor
stats show`, PKI tokens...), deprecated aliases and flags.
Auth types: password, token, v3applicationcredential, v3totp, admin_token and none (no OIDC/SAML).

## Layout

- `internal/cloud`: clouds.yaml / `OS_*` config, keystone auth, token cache, endpoints.
- `internal/console`: serial (websocket) and noVNC (RFB + text recognition) console clients.
- `internal/cli`: command registry, flag parsing, help, completion, lookups (`Find`, `FindID`,
  `ProjectID`...), output rendering.
- `internal/svc/<service>`: the commands, one `cli.Register` per family.
- `internal/web`: the `web` command, its HTTP API and the embedded page (`static/`, plain JS).
