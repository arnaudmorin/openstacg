// Package objectstore implements the Object Storage (Swift) API v1 commands
// (https://docs.openstack.org/api-ref/object-store/), and the S3 ones.
package objectstore

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

type M = cli.M

// maxCount bounds the listing done before asking for a confirmation.
const maxCount = 100000

var retryDelay = time.Second

type item struct {
	name, version string
	size          int64
}

// target is a set of objects to delete recursively.
type target struct {
	label string
	// page returns the items matching q and the query of the next page, nil at the end.
	page func(q url.Values) ([]item, url.Values, error)
	// del returns how many items it deleted, and an error if any is left.
	del func([]item) (int, error)
	// finish, if set, runs once empty. It may fail with a 409 as listings lag behind.
	finish func() error
}

func recurseFlags(help string) []cli.Flag {
	return []cli.Flag{cli.Bool("recursive", help).Sh("r"), cli.Bool("yes", "Do not ask for confirmation (with --recursive)").Sh("y")}
}

func purge(c *cli.Ctx, targets []target, question string) error {
	if c.Bool("yes") {
		for _, t := range targets {
			if _, _, err := t.page(url.Values{}); err != nil {
				return err
			}
		}
	} else {
		var lines []string
		for _, t := range targets {
			n, err := t.count()
			if err != nil {
				return err
			}
			lines = append(lines, t.label+": "+n)
		}
		if err := c.Confirm(strings.Join(lines, "\n") + "\n" + question); err != nil {
			return err
		}
	}
	labels := make([]string, len(targets))
	byLabel := map[string]target{}
	for i, t := range targets {
		labels[i], byLabel[t.label] = t.label, t
	}
	return c.Each(labels, "delete", func(l string) error { return byLabel[l].purge(c) })
}

func (t target) count() (string, error) {
	n, size := 0, int64(0)
	for q := (url.Values{}); q != nil; {
		items, next, err := t.page(q)
		if err != nil {
			return "", err
		}
		for _, it := range items {
			size += it.size
		}
		if n += len(items); n >= maxCount && next != nil {
			return fmt.Sprintf("more than %d objects", n), nil
		}
		q = next
	}
	what := "objects"
	if n == 1 {
		what = "object"
	}
	return fmt.Sprintf("%d %s, %sB", n, what, cli.Size(size)), nil
}

func (t target) purge(c *cli.Ctx) error {
	total := 0
	defer func() { fmt.Fprintf(c.Stderr(), "%s: %d objects deleted\n", t.label, total) }()
	for idle := 0; ; {
		n, err := t.empty(c, total)
		total += n
		retry := n > 0
		if err == nil {
			if t.finish == nil {
				return nil
			}
			if err = t.finish(); err == nil {
				return nil
			}
			if !cloud.IsStatus(err, 409) {
				return err
			}
			retry = true
		}
		if n == 0 {
			idle++
		}
		if !retry || idle > 5 {
			return err
		}
		time.Sleep(retryDelay)
	}
}

// empty deletes every object once, going on after a failure.
func (t target) empty(c *cli.Ctx, before int) (int, error) {
	n := 0
	var failed error
	for q := (url.Values{}); q != nil; {
		items, next, err := t.page(q)
		if err != nil {
			return n, err
		}
		for some := range slices.Chunk(items, 1000) {
			d, err := t.del(some)
			if err != nil {
				failed = err
			}
			n += d
			c.Progress(fmt.Sprintf("%d objects deleted", before+n))
		}
		q = next
	}
	return n, failed
}

// escape percent-encodes all but the unreserved characters and "/".
func escape(name string) string {
	return strings.NewReplacer("+", "%20", "%2F", "/").Replace(url.QueryEscape(name))
}

type file struct {
	path, name string
	size       int64
}

// files checks the files to upload and names their objects.
func files(c *cli.Ctx) ([]file, error) {
	paths := c.Args("filename")
	if c.Has("name") && len(paths) > 1 {
		return nil, cli.Errorf("--name can only be used with one file")
	}
	var out []file
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !st.Mode().IsRegular() {
			return nil, cli.Errorf("%s is not a regular file", p)
		}
		name := c.Str("name")
		if name == "" {
			name = filepath.ToSlash(filepath.Clean("/" + p))[1:]
		}
		out = append(out, file{p, name, st.Size()})
	}
	return out, nil
}

// save writes objects to --file, or to their own name under the current directory.
func save(c *cli.Ctx, get func(name string) (io.ReadCloser, error)) error {
	names := c.Args("object")
	if c.Has("file") && len(names) > 1 {
		return cli.Errorf("--file can only be used with one object")
	}
	return c.Each(names, "object", func(name string) error {
		body, err := get(name)
		if err != nil {
			return err
		}
		defer body.Close()
		if c.Str("file") == "-" {
			_, err := io.Copy(c.Out, body)
			return err
		}
		f, err := create(c.Str("file"), name)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, body)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return err
	})
}

func create(path, object string) (*os.File, error) {
	if path != "" {
		return os.Create(path)
	}
	// The root keeps names like ../x or /etc/x out of the rest of the disk.
	root, err := os.OpenRoot(".")
	if err != nil {
		return nil, err
	}
	defer root.Close()
	name := filepath.FromSlash(object)
	if err := root.MkdirAll(filepath.Dir(name), 0o777); err != nil {
		return nil, err
	}
	return root.Create(name)
}
