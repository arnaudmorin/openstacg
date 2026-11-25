# openstacg

A fast OpenStack command line client written in Go, a single static binary named `openstack`.

It keeps the command names and main flags of python-openstackclient
(`openstack server list --long -f json` still works), but talks to the APIs directly, following
the [api-ref](https://docs.openstack.org/api-ref/) of each service, and prints the API field names.

    make            # builds bin/openstack
    make install    # installs to /usr/local/bin

Services: identity v3, compute v2.1, network v2.0, image v2, block storage v3, workflow v2 (mistral:
workflows, workbooks, executions, tasks, actions, triggers, environments, members, code sources,
dynamic actions), plus quotas, limits, availability zones and versions. `openstack --help` lists the commands,
`openstack help <command>` shows one. Command words can be abbreviated (`openstack ser li`).

## What is different from python-openstackclient

- **Token cache.** The keystone token (with its catalog and the discovered microversions) is kept in
  `~/.cache/openstacg/` (mode 0600) and reused until it expires, so most commands do a single API
  call. A 401 drops the cache and authenticates again. Disable with `--no-cache` or `OS_TOKEN_CACHE=0`.
  `token revoke` and `user password set` drop it.
- **No useless round-trips.** IDs are used as-is (no "does it exist" GET); names cost one filtered
  list call. The current project, user and domains are read from the token, so `--project demo`
  needs no keystone call. Neutron lists request only the shown columns (`fields=`). `server list`
  only fetches the images it shows, and reads flavors from the server (2.47+). `token issue` and
  `catalog list` make no call at all. Use `--timing` to see each call.
- **Microversions.** Compute and block storage use the highest microversion supported by both the
  client (2.100 / 3.71) and the server, unless `--os-compute-api-version` / `--os-volume-api-version`
  is set. Commands needing a newer version say so.
- **Output.** `-f table|json|yaml|value`, `-c <column>`, `--sort-column`. Tables are colored on a
  terminal (status values too) and fit the terminal width; `--color never|always` or `NO_COLOR`.
  Values are printed as JSON types (`true`, `null` → empty), not Python repr.
- Global flags (`--os-*`, `--debug`, `--timing`) can be put anywhere on the line.
- Mistral: input, params and env values are sent as JSON objects (per the api-ref), given inline or
  as a JSON/YAML file. `event trigger update` is added (in the api-ref, missing from
  python-mistralclient).
- Shell completion: `source <(openstack complete)`.

## Dropped

Federation (identity providers, mappings, protocols, service providers, SAML), OAuth consumers and
tokens, EC2 credentials, trusts, registered limits, glance metadefs, object store, `project
cleanup`, `module list`, `compute agent *` (removed from Nova), the interactive mode,
`--extra-property`, image signing, deprecated aliases and flags.
Auth types: password, token, v3applicationcredential, v3totp, admin_token and none (no OIDC/SAML).

## Layout

- `internal/cloud`: clouds.yaml / `OS_*` config, keystone auth, token cache, endpoints, microversions.
- `internal/cli`: command registry, flag parsing, help, completion, lookups (`Find`, `FindID`,
  `ProjectID`...), output rendering.
- `internal/svc/<service>`: the commands, one `cli.Register` per family.
