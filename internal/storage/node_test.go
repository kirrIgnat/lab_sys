package storage

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoundRobin(t *testing.T) {
	s := &RoundRobinSelector{}
	if _, err := s.Select(nil); err != ErrUnavailable {
		t.Fatalf("want %v, got %v", ErrUnavailable, err)
	}

	nodes := []StorageNode{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	for _, want := range []string{"a", "b", "c", "a"} {
		node, err := s.Select(nodes)
		if err != nil || node.ID != want {
			t.Fatalf("want %s, got %s, err %v", want, node.ID, err)
		}
	}
}

func TestNode(t *testing.T) {
	node, err := NewNode("storage-1", t.TempDir(), 4)
	if err != nil {
		t.Fatal(err)
	}
	h := node.Handler()
	path := "/internal/files/9f71616c-d9a4-4a14-9e76-78644895c51b"
	for _, tc := range []struct {
		method string
		body   string
		code   int
	}{
		{"PUT", "12345", 413},
		{"PUT", "test", 201},
		{"PUT", "new", 409},
		{"GET", "", 200},
		{"DELETE", "", 200},
		{"GET", "", 404},
	} {
		req := httptest.NewRequest(tc.method, path, strings.NewReader(tc.body))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Fatalf("%s: want %d, got %d", tc.method, tc.code, w.Code)
		}
		if tc.code == 200 && tc.method == "GET" && w.Body.String() != "test" {
			t.Fatal(w.Body.String())
		}
	}
}
