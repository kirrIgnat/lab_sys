package file

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"path/filepath"
	"storage/internal/httpx"
	"storage/internal/id"
	"strconv"
	"strings"
	"time"
)

type Handler struct {
	Service  *Service
	MaxBytes int64
	Ping     func(context.Context) error
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/files", h.upload)
	mux.HandleFunc("GET /api/v1/files", h.list)
	mux.HandleFunc("GET /api/v1/files/{id}", h.download)
	mux.HandleFunc("DELETE /api/v1/files/{id}", h.remove)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if h.Ping != nil {
			if e := h.Ping(ctx); e != nil {
				httpx.Error(w, 503, "database unavailable")
				return
			}
		}
		httpx.JSON(w, 200, map[string]string{"status": "ok"})
	})
	return mux
}


func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, h.MaxBytes+(1<<20))
	err := r.ParseMultipartForm(1 << 20)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			httpx.Error(w, 413, "file too large")
		} else {
			httpx.Error(w, 400, "expected multipart/form-data with file field")
		}
		return
	}
	if len(r.MultipartForm.File) != 1 || len(r.MultipartForm.File["file"]) != 1 {
		httpx.Error(w, 400, "provide exactly one file in field file")
		return
	}
	f, header, err := r.FormFile("file")
	if err != nil {
		httpx.Error(w, 400, "missing file")
		return
	}
	defer f.Close()
	if header.Size > h.MaxBytes {
		httpx.Error(w, 413, "file too large")
		return
	}
	name := filepath.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
	if name == "" || name == "." {
		httpx.Error(w, 400, "empty filename")
		return
	}
	contentType := header.Header.Get("Content-Type")
	if _, _, err = mime.ParseMediaType(contentType); err != nil {
		contentType = "application/octet-stream"
	}
	result, err := h.Service.Upload(r.Context(), name, contentType, header.Size, f)
	if err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Location", "/api/v1/files/"+result.ID)
	httpx.JSON(w, 201, result)
}


func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	files, e := h.Service.List(r.Context())
	if e != nil {
		h.fail(w, e)
		return
	}
	httpx.JSON(w, 200, files)
}


func valid(w http.ResponseWriter, r *http.Request) bool {
	if !id.Valid(r.PathValue("id")) {
		httpx.Error(w, 400, "invalid file UUID")
		return false
	}
	return true
}


func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	if !valid(w, r) {
		return
	}
	f, body, e := h.Service.Download(r.Context(), r.PathValue("id"))
	if e != nil {
		h.fail(w, e)
		return
	}
	defer body.Close()
	if r.Method == http.MethodHead {
		w.Header().Set("Content-Type", f.ContentType)
		w.Header().Set("Content-Length", strconv.FormatInt(f.Size, 10))
		return
	}
	buf := make([]byte, 32*1024)
	n, readErr := io.ReadFull(body, buf)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		httpx.Error(w, 502, "storage download failed")
		return
	}
	if (readErr != nil && int64(n) != f.Size) || int64(n) > f.Size {
		httpx.Error(w, 502, "storage size mismatch")
		return
	}
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	w.Header().Set("Content-Length", strconv.FormatInt(f.Size, 10))
	written, e := w.Write(buf[:n])
	if e != nil {
		panic(http.ErrAbortHandler)
	}
	total := int64(written)
	if readErr == nil {
		more, err := io.Copy(w, body)
		total += more
		if err != nil {
			slog.Error("download interrupted", "file_id", f.ID, "error", err)
			panic(http.ErrAbortHandler)
		}
	}
	if total != f.Size {
		slog.Error("download size mismatch", "file_id", f.ID, "expected", f.Size, "actual", total)
		panic(http.ErrAbortHandler)
	}

}


func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	if !valid(w, r) {
		return
	}
	if e := h.Service.Delete(r.Context(), r.PathValue("id")); e != nil {
		h.fail(w, e)
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "deleted"})
}


func (h *Handler) fail(w http.ResponseWriter, e error) {
	slog.Error("file operation failed", "error", e)
	switch {
	case errors.Is(e, ErrNotFound):
		httpx.Error(w, 404, "file not found")
	case errors.Is(e, ErrUnavailable):
		httpx.Error(w, 503, "storage node unavailable")
	default:
		httpx.Error(w, 500, "internal server error")
	}
}
