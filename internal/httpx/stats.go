package httpx

import (
	"fmt"
	"maps"
	"net/http"
	"os"
	"sync"
	"time"
)

var startedAt = time.Now().UTC()

type stats struct {
	Service string         `json:"service"`
	Version string         `json:"version"`
	Started time.Time      `json:"started_at"`
	Total   uint64         `json:"requests_total"`
	Codes   map[int]uint64 `json:"status_codes"`
}

func withStats(next http.Handler) http.Handler {
	s := stats{
		Service: os.Getenv("NODE_ID"),
		Version: os.Getenv("APP_VERSION"),
		Started: startedAt,
		Codes:   make(map[int]uint64),
	}
	if s.Service == "" {
		s.Service = "file-service"
	}
	if s.Version == "" {
		s.Version = "dev"
	}

	var mu sync.Mutex
	snapshot := func() stats {
		mu.Lock()
		defer mu.Unlock()
		result := s
		result.Codes = maps.Clone(s.Codes)
		return result
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, r *http.Request) {
		JSON(w, 200, snapshot())
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		data := snapshot()
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		fmt.Fprintln(w, "# TYPE storage_start_time_seconds gauge")
		fmt.Fprintf(w, "storage_start_time_seconds{service=%q,version=%q} %d\n", data.Service, data.Version, data.Started.Unix())
		fmt.Fprintln(w, "# TYPE storage_requests_total counter")
		fmt.Fprintf(w, "storage_requests_total{service=%q} %d\n", data.Service, data.Total)
		fmt.Fprintln(w, "# TYPE storage_responses_total counter")
		for code, n := range data.Codes {
			fmt.Fprintf(w, "storage_responses_total{service=%q,code=\"%d\"} %d\n", data.Service, code, n)
		}
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		rw := &recorder{ResponseWriter: w}
		next.ServeHTTP(rw, r)
		if rw.code == 0 {
			rw.code = 200
		}
		mu.Lock()
		s.Total++
		s.Codes[rw.code]++
		mu.Unlock()
	})
	return mux
}
