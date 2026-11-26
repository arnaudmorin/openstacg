package keymanager

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

var secretCols = cli.Cols("Secret href", "secret_ref", "Name", "name", "Created", "created", "Status", "status",
	"Content types", "content_types", "Algorithm", "algorithm", "Bit length", "bit_length", "Secret type", "secret_type",
	"Mode", "mode", "Expiration", "expiration", "Secret store id", "secret_store_id", "Secret store href", "secret_store_ref")

var consumerCols = cli.Cols("Service", "service", "Resource type", "resource_type", "Resource id", "resource_id", "Created", "created")

func init() {
	uri := cli.Pos("URI", "Secret href, UUID or name")
	consumerFlags := func(verb string) []cli.Flag {
		return []cli.Flag{
			cli.Str("service-type-name", "The service that "+verb+" the secret").Sh("s").Req(),
			cli.Str("resource-type", "The type of resource that "+verb+" the secret").Sh("t").Req(),
			cli.Str("resource-id", "The ID of the resource that "+verb+" the secret").Sh("i").Req(),
		}
	}
	secretTypes := []string{"symmetric", "public", "private", "certificate", "passphrase", "opaque"}
	cli.Register("key-manager",
		cli.Cmd{
			Name: "secret list", Help: "List secrets", Out: cli.OutList,
			Flags: join(pageFlags, []cli.Flag{
				cli.Str("name", "Filter by secret name").Sh("n"),
				cli.Str("algorithm", "Filter by algorithm").Sh("a"),
				cli.Int("bit-length", "Filter by bit length").Sh("b"),
				cli.Str("mode", "Filter by algorithm mode").Sh("m"),
				cli.Str("secret-type", "Filter by secret type").Sh("s").OneOf(secretTypes...),
				cli.Bool("acl-only", "List the secrets whose ACL contains the current user, in any project"),
				cli.Str("created", "Date filter on creation, e.g. gte:2026-01-01T00:00:00,lt:2026-02-01T00:00:00"),
				cli.Str("updated", "Date filter on update"),
				cli.Str("expiration", "Date filter on expiration"),
				cli.Str("sort", "Comma-separated sort keys with an optional :asc/:desc, e.g. created:desc"),
			}),
			Run: secretList,
		},
		cli.Cmd{
			Name: "secret get", Help: "Retrieve a secret or its payload", Out: cli.OutShow,
			Args: []cli.Arg{uri},
			Flags: []cli.Flag{
				cli.Bool("decrypt", "Retrieve the unencrypted secret data").Sh("d"),
				cli.Bool("payload", "Retrieve the unencrypted secret data").Sh("p"),
				cli.Str("file", "Save the payload to this new file").Sh("F").Meta("<filename>"),
				cli.Str("payload_content_type", "Content type of the decrypted secret").Sh("t").Def("text/plain"),
			},
			Excl: [][]string{{"decrypt", "payload", "file"}},
			Run:  secretGet,
		},
		cli.Cmd{
			Name: "secret store", Help: "Store a secret", Out: cli.OutShow,
			Flags: []cli.Flag{
				cli.Str("name", "A human-friendly name").Sh("n"),
				cli.Str("secret-type", "Secret type").Sh("s").OneOf(secretTypes...).Def("opaque"),
				cli.Str("payload-content-type", `Type/format of the secret data; "text/plain" is assumed to be UTF-8`).Sh("t"),
				cli.Str("payload-content-encoding", `Required if --payload-content-type is "application/octet-stream"`).Sh("e").OneOf("base64"),
				cli.Str("algorithm", "Algorithm").Sh("a").Def("aes"),
				cli.Int("bit-length", "Bit length").Sh("b").Def("256"),
				cli.Str("mode", "Algorithm mode; used only for reference").Sh("m").Def("cbc"),
				cli.Str("expiration", "Expiration time in ISO 8601 format").Sh("x"),
				cli.Str("payload", "The unencrypted secret data").Sh("p"),
				cli.Str("file", "File containing the secret payload").Sh("F").Meta("<filename>"),
			},
			Excl: [][]string{{"payload", "file"}},
			Run:  secretStore,
		},
		cli.Cmd{
			Name: "secret update", Help: "Add the payload of a secret stored without one",
			Args: []cli.Arg{uri, cli.Pos("payload", "The unencrypted secret")},
			Flags: []cli.Flag{
				cli.Str("payload-content-type", "Content type of the payload").Sh("t").Def("text/plain"),
				cli.Str("payload-content-encoding", "Content encoding of the payload").Sh("e").OneOf("base64"),
			},
			Run: secretUpdate,
		},
		cli.Cmd{
			Name: "secret delete", Help: "Delete secrets",
			Args:  []cli.Arg{cli.PosMany("URI", "Secret href, UUID or name")},
			Flags: []cli.Flag{cli.Bool("force", "Delete secrets that have consumers").Sh("f")},
			Run: kSecret.del("URI", func(c *cli.Ctx) url.Values {
				if c.Bool("force") {
					return url.Values{"force": {"true"}}
				}
				return nil
			}),
		},
		cli.Cmd{
			Name: "secret migrate", Help: "Migrate a secret to a different secret store",
			Args:  []cli.Arg{uri},
			Flags: []cli.Flag{cli.Str("secret-store", "Destination secret store (href or UUID)").Req()},
			Run: func(c *cli.Ctx) error {
				sid, err := kStore.id(c, c.Str("secret-store"))
				if err != nil {
					return err
				}
				p, err := kSecret.path(c, c.Arg("URI"), "secret-store", sid)
				if err != nil {
					return err
				}
				_, err = c.Put(svc, p, nil)
				return err
			},
		},
		cli.Cmd{
			Name: "secret consumer create", Help: "Create a consumer for a secret",
			Args: []cli.Arg{uri}, Flags: consumerFlags("will consume"),
			Run: func(c *cli.Ctx) error { return secretConsumer(c, "POST") },
		},
		cli.Cmd{
			Name: "secret consumer delete", Help: "Delete a consumer from a secret",
			Args: []cli.Arg{uri}, Flags: consumerFlags("is consuming"),
			Run: func(c *cli.Ctx) error { return secretConsumer(c, "DELETE") },
		},
		cli.Cmd{
			Name: "secret consumer list", Help: "List the consumers of a secret", Out: cli.OutList,
			Args: []cli.Arg{uri}, Flags: pageFlags,
			Run: func(c *cli.Ctx) error {
				p, err := kSecret.path(c, c.Arg("URI"), "consumers")
				if err != nil {
					return err
				}
				items, err := page(c, p, "consumers", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, consumerCols)
			},
		},
	)
}

func secretList(c *cli.Ctx) error {
	q := url.Values{}
	for _, f := range [][2]string{{"name", "name"}, {"algorithm", "alg"}, {"mode", "mode"}, {"secret-type", "secret_type"},
		{"created", "created"}, {"updated", "updated"}, {"expiration", "expiration"}, {"sort", "sort"}} {
		setQ(c, q, f[0], f[1])
	}
	if c.Int("bit-length") > 0 {
		q.Set("bits", c.Str("bit-length"))
	}
	if c.Bool("acl-only") {
		q.Set("acl_only", "true")
	}
	items, err := page(c, "/secrets", "secrets", q)
	if err != nil {
		return err
	}
	return c.PrintList(items, secretCols)
}

func secretGet(c *cli.Ctx) error {
	ref := c.Arg("URI")
	if !c.Bool("decrypt") && !c.Bool("payload") && !c.Has("file") {
		return kSecret.show("URI")(c)
	}
	file := c.Str("file")
	if file != "" {
		if _, err := os.Stat(file); err == nil {
			return fmt.Errorf("file %s already exists", file)
		}
	}
	p, err := kSecret.path(c, ref, "payload")
	if err != nil {
		return err
	}
	ct := c.Str("payload_content_type")
	r, err := c.Do(svc, cloud.Req{Method: "GET", URL: p, Headers: map[string]string{"Accept": ct}})
	if err != nil {
		return notFound(err, kSecret, ref)
	}
	if file != "" {
		f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("file %s already exists", file)
		}
		if err != nil {
			return err
		}
		if _, err := f.Write(r.Body); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	}
	payload := string(r.Body)
	if !utf8.Valid(r.Body) {
		c.Warn("binary payload shown base64-encoded, use --file to save the raw bytes")
		payload = base64.StdEncoding.EncodeToString(r.Body)
	}
	return c.PrintPairs("Payload", payload)
}

func secretStore(c *cli.Ctx) error {
	body := M{"algorithm": c.Str("algorithm"), "mode": c.Str("mode"), "bit_length": c.Int("bit-length"),
		"secret_type": c.Str("secret-type")}
	setStr(c, body, "name", "name")
	setStr(c, body, "expiration", "expiration")
	var payload []byte
	switch {
	case c.Has("payload"):
		payload = []byte(c.Str("payload"))
	case c.Has("file"):
		b, err := cli.ReadFile(c.Str("file"))
		if err != nil {
			return err
		}
		payload = b
	}
	hasPayload := c.Has("payload") || c.Has("file")
	if hasPayload && len(payload) == 0 {
		return fmt.Errorf("invalid payload: cannot be empty")
	}
	// Like python-barbicanclient: without an explicit content type, the payload is sent as base64 octet-stream.
	if c.Has("payload-content-type") || c.Has("payload-content-encoding") {
		if hasPayload {
			body["payload"] = string(payload)
		}
		setStr(c, body, "payload-content-type", "payload_content_type")
		setStr(c, body, "payload-content-encoding", "payload_content_encoding")
	} else if hasPayload {
		body["payload"] = base64.StdEncoding.EncodeToString(payload)
		body["payload_content_type"] = "application/octet-stream"
		body["payload_content_encoding"] = "base64"
	}
	o, err := c.Post(svc, "/secrets", body)
	if err != nil {
		return err
	}
	return kSecret.showRef(c, o)
}

func secretUpdate(c *cli.Ctx) error {
	p, err := kSecret.path(c, c.Arg("URI"))
	if err != nil {
		return err
	}
	h := map[string]string{}
	if e := c.Str("payload-content-encoding"); e != "" {
		h["Content-Encoding"] = e
	}
	// A reader keeps the payload out of the --debug output.
	_, err = c.Do(svc, cloud.Req{Method: "PUT", URL: p, Body: strings.NewReader(c.Arg("payload")),
		CT: c.Str("payload-content-type"), Headers: h})
	return notFound(err, kSecret, c.Arg("URI"))
}

func secretConsumer(c *cli.Ctx, method string) error {
	p, err := kSecret.path(c, c.Arg("URI"), "consumers")
	if err != nil {
		return err
	}
	body := M{"service": c.Str("service-type-name"), "resource_type": c.Str("resource-type"), "resource_id": c.Str("resource-id")}
	_, err = c.Do(svc, cloud.Req{Method: method, URL: p, Body: body})
	return notFound(err, kSecret, c.Arg("URI"))
}
