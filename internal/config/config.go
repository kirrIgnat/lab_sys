package config

import (
	"fmt"
	"net/url"
	"os"
	"storage/internal/storage"
	"strconv"
	"strings"
	"time"
)

func Env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}


func MaxBytes() (int64, error) {
	const defaultMaxFileBytes = 100 * 1024 * 1024 // 100 мб
	n, e := strconv.ParseInt(Env("MAX_FILE_BYTES", strconv.FormatInt(defaultMaxFileBytes, 10)), 10,	64,	)
	if e != nil || n < 1 || n > 1<<40 {
		return 0, fmt.Errorf("MAX_FILE_BYTES bigger then max")
	}
	return n, nil
}


func Timeout() (time.Duration, error) {
	d, e := time.ParseDuration(Env("STORAGE_TIMEOUT", "120s"))
	if e != nil || d <= 0 {
		return 0, fmt.Errorf("invalid STORAGE_TIMEOUT")
	}
	return d, nil
}


func Nodes() ([]storage.StorageNode, error) {
	var out []storage.StorageNode
	seen := map[string]bool{}
	for _, entry := range strings.Split(Env("STORAGE_NODES", "storage-1=http://localhost:8081"), ",") {
		p := strings.SplitN(strings.TrimSpace(entry), "=", 2)
		if len(p) != 2 || p[0] == "" || seen[p[0]] {
			return nil, fmt.Errorf("invalid or duplicate STORAGE_NODES entry %q", entry)
		}
		u, e := url.Parse(p[1])
		if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return nil, fmt.Errorf("invalid node URL %q", p[1])
		}
		seen[p[0]] = true
		out = append(out, storage.StorageNode{ID: p[0], URL: strings.TrimRight(p[1], "/")})
	}
	return out, nil
}
