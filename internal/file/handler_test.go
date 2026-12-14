package file

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
)

func TestHealth(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
	}{
		{nil, 200},
		{errors.New("db offline"), 503},
	} {
		h := &Handler{Ping: func(context.Context) error { return tc.err }}
		w := httptest.NewRecorder()
		h.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/health", nil))
		if w.Code != tc.code {
			t.Fatalf("want %d, got %d", tc.code, w.Code)
		}
	}
}

func TestBadRequest(t *testing.T) {
	h := (&Handler{MaxBytes: 1024}).Routes()
	for _, tc := range []struct {
		method string
		path   string
	}{
		{"POST", "/api/v1/files"},
		{"GET", "/api/v1/files/bad-id"},
		{"DELETE", "/api/v1/files/bad-id"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != 400 {
			t.Fatalf("%s %s: %d", tc.method, tc.path, w.Code)
		}
	}
}
