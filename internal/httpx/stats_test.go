package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestStats(t *testing.T) {
	t.Setenv("NODE_ID", "storage-1")
	t.Setenv("APP_VERSION", "1.0")
	app := http.NewServeMux()
	app.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {})
	h := withStats(app)
	get := func(path string) string {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w.Body.String()
	}

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			get("/health")
			get("/missing")
			get("/stats")
		}()
	}
	wg.Wait()

	metrics := get("/metrics")
	if !strings.Contains(metrics, `storage_responses_total{service="storage-1",code="404"} 10`) {
		t.Fatal(metrics)
	}
	var s stats
	if err := json.Unmarshal([]byte(get("/stats")), &s); err != nil {
		t.Fatal(err)
	}
	if s.Total != 20 || s.Codes[200] != 10 || s.Codes[404] != 10 {
		t.Fatal(s)
	}
	if s.Service != "storage-1" || s.Version != "1.0" || s.Started.IsZero() {
		t.Fatal(s)
	}
}
