# openstacg

A fast OpenStack command line client written in Go, shipped as a single static binary.

It keeps the commands and main flags of python-openstackclient (`openstacg server list --long -f json`
works like `openstack server list --long -f json`), but calls the APIs directly, following each
service's [api-ref](https://docs.openstack.org/api-ref/). Microversioned services always use the
`latest` microversion.

![demo](docs/demo.gif)

## Install

Each push to `master` publishes a release with binaries for Linux and macOS (amd64, arm64):

    curl -Lo openstacg https://github.com/arnaudmorin/openstacg/releases/latest/download/openstacg
    chmod +x openstacg

With Go (1.26+):

    go install github.com/arnaudmorin/openstacg/cmd/openstacg@latest

From sources: `make` builds `bin/openstacg`, `make install` installs it.

## Usage

`openstacg --help` lists the commands, `openstacg help <command>` shows one. Command words can be
abbreviated (`openstacg ser li`).

## Object storage

`container` and `object` commands use Swift, `s3 bucket` and `s3 object` ones use S3. To empty a
container or a bucket, with all the versions of its objects, and delete it:

    openstacg container delete --recursive <container>
    openstacg s3 bucket delete --recursive <bucket>

`object delete --recursive <container> [<prefix>]` only deletes the objects. They all ask for a
confirmation, unless `--yes` is given.

S3 uses the keys of `ec2 credentials list` and the endpoint of the catalog, or `AWS_ACCESS_KEY_ID`,
`AWS_SECRET_ACCESS_KEY` and `AWS_ENDPOINT_URL`.

## Token cache

The keystone token is reused until it expires, so most commands make a single API call. It is kept
in the Linux kernel keyring, in memory only. The catalog that comes with it is stored in
`~/.cache/openstacg/` (mode 0600). Without a usable keyring (macOS, most containers), the token is
stored in that file too. Disable the cache with `--no-cache` or `OS_TOKEN_CACHE=0`.

## Auth plugins

Built-in auth types: password, token, v3applicationcredential, v3totp, admin_token and none.

Any other type `foo` is delegated to an `openstacg-auth-foo` program found in `PATH`. It reads the
cloud config as JSON on stdin and prints a scoped token as JSON on stdout (plus optional extra
headers to send with every request).

## Go package

The `cloud` package (clouds.yaml, authentication, token cache, endpoints and requests) can be
imported by other programs. They share the cached token with openstacg.

## Web UI

![web UI](docs/web.png)

`openstacg web` starts a web UI on 127.0.0.1 and opens it in the browser. It lists and manages the
main resources (servers, images, volumes, shares, networks, load balancers, DNS, secrets, workflows...),
uploads and downloads objects, and can run any other command from a form (Ctrl+K). Each form shows the matching command line. The keystone token never
leaves openstacg. Stop it with Ctrl+C.

## Shell completion

`openstacg complete <shell>` prints the completion script for bash, zsh or fish. It completes
command words, flags and flag values, and never calls an API.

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
