package objectstore

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

type s3Client struct {
	sess                                  *cloud.Session
	endpoint, region, key, secret, amzTok string
	mu                                    sync.Mutex // protects region
}

func env(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}

// newS3 uses the keys and endpoint of the AWS_* variables, then those of keystone.
func newS3(c *cli.Ctx) (*s3Client, error) {
	cfg, err := c.Config()
	if err != nil {
		return nil, err
	}
	s := &s3Client{key: env("AWS_ACCESS_KEY_ID"), secret: env("AWS_SECRET_ACCESS_KEY"), amzTok: env("AWS_SESSION_TOKEN"),
		endpoint: env("AWS_ENDPOINT_URL_S3", "AWS_ENDPOINT_URL"), region: env("AWS_REGION", "AWS_DEFAULT_REGION")}
	if s.endpoint == "" {
		s.endpoint = cfg.Endpoints["s3"]
	}
	if s.region == "" {
		if s.region = strings.ToLower(cfg.RegionName); s.region == "" {
			s.region = "us-east-1"
		}
	}
	if s.key == "" || s.secret == "" {
		s.amzTok = ""
		if s.key, s.secret, err = keystoneKeys(c); err != nil {
			return nil, err
		}
	}
	if s.endpoint == "" {
		if s.endpoint, err = c.Endpoint("s3"); err != nil {
			return nil, cli.Errorf("%v, or set AWS_ENDPOINT_URL", err)
		}
	}
	s.endpoint = strings.TrimRight(s.endpoint, "/")
	// Requests are signed: no keystone token is needed, nor sent.
	s.sess, err = cloud.NewSession(cfg, c.Bool("debug"), false)
	return s, err
}

func keystoneKeys(c *cli.Ctx) (string, string, error) {
	sess, err := c.Session()
	if err != nil {
		return "", "", err
	}
	items, err := c.GetAll("identity", "/users/"+url.PathEscape(sess.UserID())+"/credentials/OS-EC2", "credentials", nil)
	if err != nil {
		return "", "", err
	}
	for _, o := range items {
		if o["tenant_id"] == sess.ProjectID() {
			return cli.S(o["access"]), cli.S(o["secret"]), nil
		}
	}
	return "", "", ErrNoKey
}

var ErrNoKey = errors.New("no S3 key for this project: use 'ec2 credentials create', or set AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY")

type s3Error struct {
	Code, Message, Region string
	err                   *cloud.HTTPError
}

func (e *s3Error) Error() string { return e.err.Error() }
func (e *s3Error) Unwrap() error { return e.err }

func isS3(err error, code string) bool {
	var e *s3Error
	return errors.As(err, &e) && e.Code == code
}

type s3Req struct {
	method, bucket, key string
	query               url.Values
	body                []byte
	file                *file     // sent instead of body
	reader              io.Reader // idem, size bytes, without any retry
	size                int64
	contentType         string
	stream              bool
}

func (s *s3Client) do(rq s3Req) (*cloud.Resp, error) {
	r, err := s.send(rq)
	// The endpoint knows its region better than our configuration.
	var e *s3Error
	if errors.As(err, &e) && e.Region != "" && e.Region != s.getRegion() {
		s.mu.Lock()
		s.region = e.Region
		s.mu.Unlock()
		if rq.reader == nil {
			return s.send(rq)
		}
	}
	return r, err
}

func (s *s3Client) getRegion() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.region
}

func (s *s3Client) send(rq s3Req) (*cloud.Resp, error) {
	p := "/"
	if rq.bucket != "" {
		p = path(rq.bucket, rq.key)
	}
	// Signed queries have sorted keys and no "+".
	query := strings.ReplaceAll(rq.query.Encode(), "+", "%20")
	hash := hashHex(rq.body)
	cr := cloud.Req{Method: rq.method, NoAuth: true, Stream: rq.stream, Body: append([]byte{}, rq.body...)}
	if rq.file != nil && rq.file.size > 0 {
		f, err := os.Open(rq.file.path)
		if err != nil {
			return nil, err
		}
		cr.Body, cr.Length, hash = f, rq.file.size, "UNSIGNED-PAYLOAD"
	}
	if rq.reader != nil && rq.size > 0 {
		cr.Body, cr.Length, hash = rq.reader, rq.size, "UNSIGNED-PAYLOAD"
	}
	cr.CT = rq.contentType
	h, err := s.sign(rq.method, p, query, hash, time.Now())
	if err != nil {
		return nil, err
	}
	h["Accept"], h["Accept-Encoding"] = "*/*", "identity"
	if len(rq.body) > 0 {
		sum := md5.Sum(rq.body)
		h["Content-MD5"] = base64.StdEncoding.EncodeToString(sum[:])
	}
	cr.Headers, cr.URL = h, s.endpoint+p
	if query != "" {
		cr.URL += "?" + query
	}
	r, err := s.sess.Do(cr)
	var he *cloud.HTTPError
	if errors.As(err, &he) {
		e := &s3Error{err: he}
		if xml.Unmarshal(r.Body, e) == nil && e.Code != "" {
			he.Message = e.Code + ": " + e.Message
		}
		return nil, e
	}
	return r, err
}

func hashHex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func mac(key []byte, s string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(s))
	return h.Sum(nil)
}

// sign returns the headers of an AWS Signature Version 4.
func (s *s3Client) sign(method, path, query, hash string, now time.Time) (map[string]string, error) {
	u, err := url.Parse(s.endpoint)
	if err != nil {
		return nil, err
	}
	date := now.UTC().Format("20060102T150405Z")
	h := map[string]string{"host": u.Host, "x-amz-content-sha256": hash, "x-amz-date": date}
	if s.amzTok != "" {
		h["x-amz-security-token"] = s.amzTok
	}
	names := make([]string, 0, len(h))
	for k := range h {
		names = append(names, k)
	}
	slices.Sort(names)
	headers := ""
	for _, k := range names {
		headers += k + ":" + h[k] + "\n"
	}
	signed := strings.Join(names, ";")
	canonical := strings.Join([]string{method, u.EscapedPath() + path, query, headers, signed, hash}, "\n")
	scope := strings.Join([]string{date[:8], s.getRegion(), "s3", "aws4_request"}, "/")
	key := []byte("AWS4" + s.secret)
	for _, part := range strings.Split(scope, "/") {
		key = mac(key, part)
	}
	sig := hex.EncodeToString(mac(key, "AWS4-HMAC-SHA256\n"+date+"\n"+scope+"\n"+hashHex([]byte(canonical))))
	h["Authorization"] = "AWS4-HMAC-SHA256 Credential=" + s.key + "/" + scope + ",SignedHeaders=" + signed + ",Signature=" + sig
	delete(h, "host")
	return h, nil
}
