package web

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"path"

	"github.com/arnaudmorin/openstacg/internal/cloud"
	"github.com/arnaudmorin/openstacg/internal/svc/objectstore"
)

type objectsHandler func(st objectstore.Store, w http.ResponseWriter, r *http.Request) error

// objects runs h on Swift or S3. Names are in the query, as paths get cleaned.
func (s *Server) objects(h objectsHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		st, err := s.store(r.PathValue("store"))
		if err == nil {
			err = h(st, w, r)
		}
		if errors.Is(err, objectstore.ErrNoKey) {
			writeErr(w, http.StatusPreconditionFailed, err.Error(), "")
		} else if err != nil {
			if cloud.IsStatus(err, http.StatusForbidden) {
				s.mu.Lock()
				s.s3 = nil // the key may have been replaced
				s.mu.Unlock()
			}
			writeAPIErr(w, err)
		}
	}
}

func (s *Server) store(name string) (objectstore.Store, error) {
	c, err := s.r.Ctx()
	if err != nil {
		return nil, err
	}
	switch name {
	case "swift":
		return objectstore.NewSwift(c), nil
	case "s3":
		s.mu.Lock()
		st := s.s3
		s.mu.Unlock()
		if st != nil {
			return st, nil
		}
		if st, err = objectstore.NewS3(c); err != nil {
			return nil, err
		}
		s.mu.Lock()
		s.s3 = st
		s.mu.Unlock()
		return st, nil
	}
	return nil, errors.New("unknown store " + name)
}

func containers(st objectstore.Store, w http.ResponseWriter, _ *http.Request) error {
	items, err := st.Containers()
	if err != nil {
		return err
	}
	writeJSON(w, 200, items)
	return nil
}

func listObjects(st objectstore.Store, w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	items, next, err := st.List(q.Get("container"), q.Get("prefix"), q.Get("marker"))
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"items": items, "next": next})
	return nil
}

func countObjects(st objectstore.Store, w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	n, err := st.Count(q.Get("container"), q.Get("prefix"))
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"count": n})
	return nil
}

func upload(st objectstore.Store, w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	if q.Get("container") == "" || q.Get("name") == "" || r.ContentLength < 0 {
		writeErr(w, http.StatusBadRequest, "container, name and content length are required", "")
		return nil
	}
	if err := st.Put(q.Get("container"), q.Get("name"), r.Header.Get("Content-Type"), r.Body, r.ContentLength); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func download(st objectstore.Store, w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	o, err := st.Get(q.Get("container"), q.Get("name"))
	if err != nil {
		return err
	}
	defer o.HTTP.Body.Close()
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(q.Get("name"))}))
	if n := o.Header.Get("Content-Length"); n != "" {
		h.Set("Content-Length", n)
	}
	if _, err := io.Copy(w, o.HTTP.Body); err != nil {
		panic(http.ErrAbortHandler) // tells the browser that the file is truncated
	}
	return nil
}
