package objectstore

import (
	"io"
	"strconv"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

// Entry is a container, an object, or a folder: the names sharing a prefix up to a "/".
type Entry struct {
	Name     string `json:"name"`
	Bytes    int64  `json:"bytes"`
	Count    int64  `json:"count"`
	Modified string `json:"modified"`
	Folder   bool   `json:"folder,omitempty"`
}

// Store gives the web UI the same view of Swift and S3.
type Store interface {
	Containers() ([]Entry, error)
	// List returns a page of a folder and the marker of the next one, if any.
	List(container, prefix, marker string) ([]Entry, string, error)
	Get(container, name string) (*cloud.Resp, error)
	Put(container, name, contentType string, body io.Reader, size int64) error
	// Count describes the objects a recursive deletion would remove.
	Count(container, prefix string) (string, error)
}

const pageSize = 1000

func NewSwift(c *cli.Ctx) Store { return swiftStore{c} }

func NewS3(c *cli.Ctx) (Store, error) {
	s, err := newS3(c)
	if err != nil {
		return nil, err
	}
	// Settles the region, as uploads are not sent twice.
	s.do(s3Req{method: "GET"})
	return s, nil
}

// HasS3 tells if an S3 endpoint is known.
func HasS3(sess *cloud.Session) bool {
	_, err := sess.Endpoint("s3")
	return err == nil || env("AWS_ENDPOINT_URL_S3", "AWS_ENDPOINT_URL") != ""
}

type swiftStore struct{ c *cli.Ctx }

func integer(v any) int64 {
	n, _ := strconv.ParseInt(cli.S(v), 10, 64)
	return n
}

func (s swiftStore) Containers() ([]Entry, error) {
	rows, err := list(s.c, "", nil)
	out := []Entry{}
	for _, o := range rows {
		out = append(out, Entry{Name: cli.S(o["name"]), Bytes: integer(o["bytes"]), Count: integer(o["count"]), Modified: cli.S(o["last_modified"])})
	}
	return out, err
}

func (s swiftStore) List(container, prefix, marker string) ([]Entry, string, error) {
	rows, err := page(s.c, container, cloud.Q("prefix", prefix, "delimiter", "/", "marker", marker, "limit", pageSize))
	out := []Entry{}
	for _, o := range rows {
		if o["subdir"] != nil {
			out = append(out, Entry{Name: cli.S(o["subdir"]), Folder: true})
		} else {
			out = append(out, Entry{Name: cli.S(o["name"]), Bytes: integer(o["bytes"]), Modified: cli.S(o["last_modified"])})
		}
	}
	next := ""
	if len(out) == pageSize {
		next = out[pageSize-1].Name
	}
	return out, next, err
}

func (s swiftStore) Get(container, name string) (*cloud.Resp, error) {
	return get(s.c, container, name)
}

func (s swiftStore) Put(container, name, contentType string, body io.Reader, size int64) error {
	rq := cloud.Req{Method: "PUT", URL: path(container, name), Body: []byte{}, Length: size, CT: contentType}
	if size > 0 {
		rq.Body = body
	}
	_, err := s.c.Do(svc, rq)
	return notFound(err, "container", container)
}

func (s swiftStore) Count(container, prefix string) (string, error) {
	t, err := containerTarget(s.c, container, prefix)
	if err != nil {
		return "", err
	}
	return t.count()
}

func (s *s3Client) Containers() ([]Entry, error) {
	bs, err := s.buckets()
	out := []Entry{}
	for _, b := range bs {
		out = append(out, Entry{Name: b.Name, Modified: b.CreationDate})
	}
	return out, err
}

func (s *s3Client) List(bucket, prefix, marker string) ([]Entry, string, error) {
	p, err := s.page(bucket, cloud.Q("list-type", "2", "prefix", prefix, "delimiter", "/", "continuation-token", marker, "max-keys", pageSize))
	if err != nil {
		return nil, "", err
	}
	out := []Entry{}
	for _, d := range p.CommonPrefixes {
		out = append(out, Entry{Name: d.Prefix, Folder: true})
	}
	for _, o := range p.Contents {
		out = append(out, Entry{Name: o.Key, Bytes: o.Size, Modified: o.LastModified})
	}
	if !p.IsTruncated {
		p.NextContinuationToken = ""
	}
	return out, p.NextContinuationToken, nil
}

func (s *s3Client) Get(bucket, name string) (*cloud.Resp, error) {
	return s.do(s3Req{method: "GET", bucket: bucket, key: name, stream: true})
}

func (s *s3Client) Put(bucket, name, contentType string, body io.Reader, size int64) error {
	_, err := s.do(s3Req{method: "PUT", bucket: bucket, key: name, reader: body, size: size, contentType: contentType})
	return err
}

func (s *s3Client) Count(bucket, prefix string) (string, error) {
	return s.target(bucket, prefix).count()
}
