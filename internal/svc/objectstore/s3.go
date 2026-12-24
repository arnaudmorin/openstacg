package objectstore

import (
	"encoding/xml"
	"io"
	"net/url"
	"strings"
	"unicode"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

func init() {
	bucket := cli.Pos("bucket", "Bucket")
	cli.Register("s3",
		cli.Cmd{
			Name: "s3 bucket list", Help: "List S3 buckets", Out: cli.OutList,
			Run: withS3(func(c *cli.Ctx, s *s3Client) error {
				bs, err := s.buckets()
				if err != nil {
					return err
				}
				rows := []M{}
				for _, b := range bs {
					rows = append(rows, M{"name": b.Name, "created": b.CreationDate})
				}
				return c.PrintList(rows, cli.Cols("Name", "name", "Created At", "created"))
			}),
		},
		cli.Cmd{
			Name: "s3 bucket create", Help: "Create S3 buckets",
			Args: []cli.Arg{cli.PosMany("bucket", "New bucket name")},
			Run: withS3(func(c *cli.Ctx, s *s3Client) error {
				// Any request makes the client use the right region, needed in the body below.
				if _, err := s.do(s3Req{method: "GET"}); err != nil {
					return err
				}
				var body []byte
				if region := s.getRegion(); region != "us-east-1" {
					body = []byte("<CreateBucketConfiguration " + s3NS + "><LocationConstraint>" + region + "</LocationConstraint></CreateBucketConfiguration>")
				}
				return c.Each(c.Args("bucket"), "bucket", func(name string) error {
					if name == "" || strings.Contains(name, "/") {
						return cli.Errorf("invalid name")
					}
					_, err := s.do(s3Req{method: "PUT", bucket: name, body: body})
					return err
				})
			}),
		},
		cli.Cmd{
			Name: "s3 bucket delete", Help: "Delete S3 buckets",
			Args:  []cli.Arg{cli.PosMany("bucket", "Bucket")},
			Flags: recurseFlags("Delete the objects of the buckets first, with all their versions and unfinished uploads"),
			Run:   withS3(bucketDelete),
		},
		cli.Cmd{
			Name: "s3 object list", Help: "List the objects of an S3 bucket", Out: cli.OutList, Args: []cli.Arg{bucket},
			Flags: []cli.Flag{
				cli.Str("prefix", "Only list the names starting with this"),
				cli.Str("delimiter", "Group the names up to this character, e.g. /"),
				cli.Int("limit", "Maximum number of objects to return (up to 1000)"),
				cli.Bool("long", "List more fields"),
			},
			Run: withS3(s3ObjectList),
		},
		cli.Cmd{
			Name: "s3 object create", Help: "Upload files to an S3 bucket", Out: cli.OutList,
			Args:  []cli.Arg{bucket, cli.PosMany("filename", "File to upload")},
			Flags: []cli.Flag{cli.Str("name", "Object name, for a single file (default: the file path)")},
			Run: withS3(func(c *cli.Ctx, s *s3Client) error {
				fs, err := files(c)
				if err != nil {
					return err
				}
				rows := []M{}
				for _, f := range fs {
					r, err := s.do(s3Req{method: "PUT", bucket: c.Arg("bucket"), key: f.name, file: &f})
					if err != nil {
						return cli.Errorf("%s: %v", f.path, err)
					}
					rows = append(rows, M{"object": f.name, "bucket": c.Arg("bucket"), "etag": unquote(r.Header.Get("Etag"))})
				}
				return c.PrintList(rows, cli.Cols("object", "object", "bucket", "bucket", "etag", "etag"))
			}),
		},
		cli.Cmd{
			Name: "s3 object save", Help: "Download objects from an S3 bucket",
			Args:  []cli.Arg{bucket, cli.PosMany("object", "Object")},
			Flags: []cli.Flag{cli.Str("file", "Destination file, - for stdout (default: the object name)")},
			Run: withS3(func(c *cli.Ctx, s *s3Client) error {
				return save(c, func(name string) (io.ReadCloser, error) {
					r, err := s.do(s3Req{method: "GET", bucket: c.Arg("bucket"), key: name, stream: true})
					if err != nil {
						return nil, err
					}
					return r.HTTP.Body, nil
				})
			}),
		},
		cli.Cmd{
			Name: "s3 object delete", Help: "Delete objects from an S3 bucket",
			Args:  []cli.Arg{bucket, cli.PosAny("object", "Object, or name prefix with --recursive (default: all the objects)")},
			Flags: recurseFlags("Delete all the objects whose name starts with the given prefixes, with all their versions and unfinished uploads"),
			Run:   withS3(s3ObjectDelete),
		},
	)
}

const s3NS = `xmlns="http://s3.amazonaws.com/doc/2006-03-01/"`

func withS3(run func(*cli.Ctx, *s3Client) error) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		s, err := newS3(c)
		if err != nil {
			return err
		}
		return run(c, s)
	}
}

func unquote(etag string) string { return strings.Trim(etag, `"`) }

func (s *s3Client) get(bucket string, q url.Values, out any) error {
	r, err := s.do(s3Req{method: "GET", bucket: bucket, query: q})
	if err != nil {
		return err
	}
	return xml.Unmarshal(r.Body, out)
}

type s3Bucket struct{ Name, CreationDate string }

func (s *s3Client) buckets() ([]s3Bucket, error) {
	var res struct {
		Buckets struct{ Bucket []s3Bucket }
	}
	err := s.get("", nil, &res)
	return res.Buckets.Bucket, err
}

type s3Object struct {
	Key, VersionId, UploadId         string
	LastModified, ETag, StorageClass string
	Size                             int64
}

// s3Page is a page of objects, versions or uploads.
type s3Page struct {
	IsTruncated           bool
	NextContinuationToken string
	NextKeyMarker         string
	NextVersionIdMarker   string
	NextUploadIdMarker    string
	EncodingType          string
	Contents              []s3Object
	Version, DeleteMarker []s3Object
	Upload                []s3Object
	CommonPrefixes        []struct{ Prefix string }
}

// page asks for encoded names, as XML cannot hold all the characters.
func (s *s3Client) page(bucket string, q url.Values) (*s3Page, error) {
	q.Set("encoding-type", "url")
	p := &s3Page{}
	if err := s.get(bucket, q, p); err != nil {
		return nil, err
	}
	if p.EncodingType != "url" {
		return p, nil
	}
	names := []*string{&p.NextKeyMarker}
	for _, l := range [][]s3Object{p.Contents, p.Version, p.DeleteMarker, p.Upload} {
		for i := range l {
			names = append(names, &l[i].Key)
		}
	}
	for i := range p.CommonPrefixes {
		names = append(names, &p.CommonPrefixes[i].Prefix)
	}
	for _, n := range names {
		v, err := url.QueryUnescape(*n)
		if err != nil {
			return nil, err
		}
		*n = v
	}
	return p, nil
}

func s3ObjectList(c *cli.Ctx, s *s3Client) error {
	q := cloud.Q("list-type", "2", "prefix", c.Str("prefix"), "delimiter", c.Str("delimiter"), "max-keys", c.Str("limit"))
	rows := []M{}
	for {
		p, err := s.page(c.Arg("bucket"), q)
		if err != nil {
			return err
		}
		for _, d := range p.CommonPrefixes {
			rows = append(rows, M{"name": d.Prefix})
		}
		for _, o := range p.Contents {
			rows = append(rows, M{"name": o.Key, "bytes": o.Size, "hash": unquote(o.ETag), "class": o.StorageClass, "modified": o.LastModified})
		}
		if !p.IsTruncated || p.NextContinuationToken == "" || c.Has("limit") {
			break
		}
		q.Set("continuation-token", p.NextContinuationToken)
	}
	cols := cli.Cols("Name", "name")
	if c.Bool("long") {
		cols = cli.Cols("Name", "name", "Bytes", "bytes", "Hash", "hash", "Storage Class", "class", "Last Modified", "modified")
	}
	return c.PrintList(rows, cols)
}

func bucketDelete(c *cli.Ctx, s *s3Client) error {
	names := c.Args("bucket")
	del := func(name string) error {
		_, err := s.do(s3Req{method: "DELETE", bucket: name})
		return err
	}
	if !c.Bool("recursive") {
		return c.Each(names, "bucket", func(name string) error {
			err := del(name)
			if isS3(err, "BucketNotEmpty") {
				return cli.Errorf("not empty, use --recursive to delete its objects too")
			}
			return err
		})
	}
	var ts []target
	for _, name := range names {
		t := s.target(name, "")
		abort := t.finish
		t.finish = func() error {
			if err := abort(); err != nil {
				return err
			}
			return del(name)
		}
		ts = append(ts, t)
	}
	return purge(c, ts, "Delete these buckets and all their objects? This cannot be undone.")
}

func s3ObjectDelete(c *cli.Ctx, s *s3Client) error {
	name, objects := c.Arg("bucket"), c.Args("object")
	if !c.Bool("recursive") {
		if len(objects) == 0 {
			return cli.Errorf("give the objects to delete, or --recursive to delete them all")
		}
		return c.Each(objects, "object", func(o string) error {
			if o == "" {
				return cli.Errorf("empty name")
			}
			_, err := s.do(s3Req{method: "DELETE", bucket: name, key: o})
			return err
		})
	}
	if len(objects) == 0 {
		objects = []string{""}
	}
	var ts []target
	for _, prefix := range objects {
		ts = append(ts, s.target(name, prefix))
	}
	return purge(c, ts, "Delete these objects? This cannot be undone.")
}

func (s *s3Client) target(bucket, prefix string) target {
	versions := true
	return target{
		label: bucket + "/" + prefix,
		page: func(q url.Values) ([]item, url.Values, error) {
			if prefix != "" {
				q.Set("prefix", prefix)
			}
			if versions {
				q.Set("versions", "")
				p, err := s.page(bucket, q)
				if err == nil {
					var next url.Values
					if p.IsTruncated {
						next = cloud.Q("key-marker", p.NextKeyMarker, "version-id-marker", p.NextVersionIdMarker)
					}
					return items(append(p.Version, p.DeleteMarker...)), next, nil
				}
				if !isS3(err, "NotImplemented") {
					return nil, nil, err
				}
				versions = false
				q.Del("versions")
			}
			q.Set("list-type", "2")
			p, err := s.page(bucket, q)
			if err != nil {
				return nil, nil, err
			}
			var next url.Values
			if p.IsTruncated {
				next = cloud.Q("continuation-token", p.NextContinuationToken)
			}
			return items(p.Contents), next, nil
		},
		del:    func(its []item) (int, error) { return s.deleteAll(bucket, its) },
		finish: func() error { return s.abortUploads(bucket, prefix) },
	}
}

func items(objects []s3Object) []item {
	out := make([]item, len(objects))
	for i, o := range objects {
		out[i] = item{o.Key, o.VersionId, o.Size}
	}
	return out
}

type s3ID struct {
	Key       string
	VersionId string `xml:",omitempty"`
}

func (s *s3Client) deleteAll(bucket string, its []item) (int, error) {
	var ids []s3ID
	var single []item
	for _, it := range its {
		if strings.ContainsFunc(it.name, func(r rune) bool {
			return unicode.IsControl(r) || r == unicode.ReplacementChar || r > 0xfffd && r < 0x10000
		}) {
			single = append(single, it)
		} else {
			ids = append(ids, s3ID{it.name, it.version})
		}
	}
	n, failed := each(single, func(it item) error {
		_, err := s.do(s3Req{method: "DELETE", bucket: bucket, key: it.name, query: cloud.Q("versionId", it.version)})
		return err
	})
	if len(ids) == 0 {
		return n, failed
	}
	body, err := xml.Marshal(struct {
		XMLName xml.Name `xml:"http://s3.amazonaws.com/doc/2006-03-01/ Delete"`
		Object  []s3ID
		Quiet   bool
	}{Object: ids, Quiet: true})
	if err != nil {
		return n, err
	}
	r, err := s.do(s3Req{method: "POST", bucket: bucket, query: url.Values{"delete": {""}}, body: body})
	if err != nil {
		return n, err
	}
	var res struct {
		Error []struct{ Key, Code, Message string }
	}
	if err := xml.Unmarshal(r.Body, &res); err != nil {
		return n, err
	}
	for _, e := range res.Error {
		failed = cli.Errorf("%s: %s: %s", e.Key, e.Code, e.Message)
	}
	return n + len(ids) - len(res.Error), failed
}

// abortUploads frees the parts of the unfinished uploads, which are not listed as objects.
func (s *s3Client) abortUploads(bucket, prefix string) error {
	q := url.Values{}
	for {
		q.Set("uploads", "")
		if prefix != "" {
			q.Set("prefix", prefix)
		}
		p, err := s.page(bucket, q)
		if isS3(err, "NotImplemented") {
			return nil
		}
		if err != nil {
			return err
		}
		for _, u := range p.Upload {
			_, err := s.do(s3Req{method: "DELETE", bucket: bucket, key: u.Key, query: cloud.Q("uploadId", u.UploadId)})
			if err != nil && !isS3(err, "NoSuchUpload") {
				return err
			}
		}
		if !p.IsTruncated {
			return nil
		}
		q = cloud.Q("key-marker", p.NextKeyMarker, "upload-id-marker", p.NextUploadIdMarker)
	}
}
