package storage

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"storage/internal/httpx"
	"storage/internal/id"
	"sync"
)

type Node struct {
	mu        sync.Mutex
	Name, Dir string
	MaxBytes  int64
}

func NewNode(name, dir string, max int64) (*Node, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, ".deleted"), 0700); err != nil {
		return nil, err
	}
	return &Node{Name: name, Dir: dir, MaxBytes: max}, nil
}


func (n *Node) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]string{"status": "ok", "node": n.Name})
	})
	mux.HandleFunc("PUT /internal/files/{id}", n.put)
	mux.HandleFunc("GET /internal/files/{id}", n.get)
	mux.HandleFunc("DELETE /internal/files/{id}", n.remove)
	return mux
}


func (n *Node) path(w http.ResponseWriter, r *http.Request) (string, bool) {
	value := r.PathValue("id")
	if !id.Valid(value) {
		httpx.Error(w, 400, "invalid file UUID")
		return "", false
	}
	return filepath.Join(n.Dir, value), true
}


func (n *Node) put(w http.ResponseWriter, r *http.Request) {
	path, ok := n.path(w, r)
	if !ok {
		return
	}
	f, e := os.CreateTemp(n.Dir, ".upload-*")
	if e != nil {
		n.fail(w, e)
		return
	}
	defer os.Remove(f.Name())
	defer f.Close()
	_, e = io.Copy(f, http.MaxBytesReader(w, r.Body, n.MaxBytes))
	if e != nil {
		var limit *http.MaxBytesError
		if errors.As(e, &limit) {
			httpx.Error(w, 413, "file too large")
		} else if pe := new(os.PathError); errors.As(e, &pe) {
			n.fail(w, e)
		} else {
			httpx.Error(w, 400, "incomplete upload")
		}
		return
	}
	if e = f.Sync(); e != nil {
		n.fail(w, e)
		return
	}
	if e = f.Close(); e != nil {
		n.fail(w, e)
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, err := os.Stat(filepath.Join(n.Dir, ".deleted", r.PathValue("id"))); err == nil {
		httpx.Error(w, 409, "file was deleted")
		return
	} else if !errors.Is(err, os.ErrNotExist) {
		n.fail(w, err)
		return
	}

	if e = os.Link(f.Name(), path); e != nil {
		if errors.Is(e, os.ErrExist) {
			httpx.Error(w, 409, "file already exists")
		} else {
			n.fail(w, e)
		}
		return
	}
	if e = syncDir(n.Dir); e != nil {
		n.fail(w, e)
		return
	}
	httpx.JSON(w, 201, map[string]string{"id": r.PathValue("id"), "node": n.Name})
}


func (n *Node) get(w http.ResponseWriter, r *http.Request) {
	path, ok := n.path(w, r)
	if !ok {
		return
	}
	f, e := os.Open(path)
	if errors.Is(e, os.ErrNotExist) {
		httpx.Error(w, 404, "file not found")
		return
	}
	if e != nil {
		n.fail(w, e)
		return
	}
	defer f.Close()
	stat, e := f.Stat()
	if e != nil {
		n.fail(w, e)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", stat.ModTime(), f)
}


func (n *Node) remove(w http.ResponseWriter, r *http.Request) {
	path, ok := n.path(w, r)
	if !ok {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	marker, e := os.OpenFile(filepath.Join(n.Dir, ".deleted", r.PathValue("id")), os.O_CREATE|os.O_WRONLY, 0600)
	if e != nil {
		n.fail(w, e)
		return
	}
	e = marker.Sync()
	closeErr := marker.Close()
	if e != nil {
		n.fail(w, e)
		return
	}
	if closeErr != nil {
		n.fail(w, closeErr)
		return
	}
	if e = syncDir(filepath.Join(n.Dir, ".deleted")); e != nil {
		n.fail(w, e)
		return
	}
	e = os.Remove(path)
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		n.fail(w, e)
		return
	}
	if e = syncDir(n.Dir); e != nil {
		n.fail(w, e)
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "deleted"})
}


func (n *Node) fail(w http.ResponseWriter, e error) {
	slog.Error("disk operation failed", "node", n.Name, "error", e)
	httpx.Error(w, 500, "storage disk error")
}



func syncDir(path string) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
