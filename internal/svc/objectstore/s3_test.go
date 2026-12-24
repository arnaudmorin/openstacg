package objectstore

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// Example of the AWS documentation ("GET Bucket (List Objects)").
func TestSign(t *testing.T) {
	s := &s3Client{endpoint: "https://examplebucket.s3.amazonaws.com", region: "us-east-1",
		key: "AKIAIOSFODNN7EXAMPLE", secret: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}
	h, err := s.sign("GET", "/", "max-keys=2&prefix=J", hashHex(nil), time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(h["Authorization"], "Signature=34b48302e7b5fa45bde8084f4b7868a86f0a534bc59db6670ed5711ef69dc6f7") {
		t.Error(h["Authorization"])
	}
}

func TestS3RecursiveDelete(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Authorization"), "/gra/s3/") {
			w.WriteHeader(400)
			io.WriteString(w, `<Error><Code>AuthorizationHeaderMalformed</Code><Region>gra</Region></Error>`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		q := r.URL.Query()
		got = append(got, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+q.Get("key-marker")+q.Get("versionId")+q.Get("uploadId")))
		switch {
		case r.URL.Path == "/typo":
			w.WriteHeader(404)
			io.WriteString(w, `<Error><Code>NoSuchBucket</Code></Error>`)
		case q.Has("versions") && q.Get("key-marker") == "":
			io.WriteString(w, `<R><EncodingType>url</EncodingType><IsTruncated>true</IsTruncated><NextKeyMarker>a+%26b</NextKeyMarker>
				<Version><Key>a+%26b</Key><VersionId>v1</VersionId></Version><DeleteMarker><Key>%01</Key><VersionId>v2</VersionId></DeleteMarker></R>`)
		case q.Has("versions"):
			io.WriteString(w, `<R></R>`)
		case q.Has("uploads"):
			io.WriteString(w, `<R><Upload><Key>up</Key><UploadId>u1</UploadId></Upload></R>`)
		case q.Has("delete"):
			if !strings.Contains(string(b), "<Object><Key>a &amp;b</Key><VersionId>v1</VersionId></Object>") {
				t.Errorf("body: %s", b)
			}
			io.WriteString(w, `<DeleteResult/>`)
		}
	}))
	defer srv.Close()
	run := func(argv ...string) int {
		got = nil
		clearEnv(t)
		t.Setenv("AWS_ACCESS_KEY_ID", "k")
		t.Setenv("AWS_SECRET_ACCESS_KEY", "s")
		return runCLI(srv.URL, append([]string{"s3", "bucket", "delete", "-r", "--yes"}, argv...)...)
	}
	if code := run("bkt", "typo"); code != 1 || slices.ContainsFunc(got, func(s string) bool { return !strings.HasPrefix(s, "GET") }) {
		t.Errorf("exit %d, %q", code, got)
	}
	want := []string{"GET /bkt", "GET /bkt", "DELETE /bkt/\x01 v2", "POST /bkt", "GET /bkt a &b", "GET /bkt", "DELETE /bkt/up u1", "DELETE /bkt"}
	if code := run("bkt"); code != 0 || !slices.Equal(got, want) {
		t.Errorf("exit %d, %s", code, fmt.Sprintf("%q", got))
	}
}
