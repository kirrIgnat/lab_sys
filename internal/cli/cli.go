package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func Run(ctx context.Context, args []string, out, errOut io.Writer) error {
	fs := flag.NewFlagSet("storage-cli", flag.ContinueOnError)
	fs.SetOutput(errOut)
	base := fs.String("url", "http://127.0.0.1:8087", "File Service URL")
	timeout := fs.Duration("timeout", 3*time.Minute, "whole request timeout")
	if e := fs.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return nil
		}
		return e
	}
	if *timeout <= 0 {
		return fmt.Errorf("timeout must be positive")
	}
	u, e := url.Parse(*base)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("invalid URL")
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return fmt.Errorf("usage: storage-cli [--url URL] health|list|upload PATH|download UUID --output PATH|delete UUID")
	}
	client := &http.Client{Timeout: *timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	endpoint := strings.TrimRight(*base, "/")
	switch rest[0] {
	case "health", "list":
		if len(rest) != 1 {
			return fmt.Errorf("unexpected arguments")
		}
		path := "/health"
		if rest[0] == "list" {
			path = "/api/v1/files"
		}
		return requestJSON(ctx, client, "GET", endpoint+path, out)
	case "delete":
		if len(rest) != 2 {
			return fmt.Errorf("delete requires UUID")
		}
		if !validID(rest[1]) {
			return fmt.Errorf("invalid UUID")
		}
		return requestJSON(ctx, client, "DELETE", endpoint+"/api/v1/files/"+rest[1], out)
	case "upload":
		if len(rest) != 2 {
			return fmt.Errorf("upload requires a file path")
		}
		return upload(ctx, client, endpoint, rest[1], out)
	case "download":
		if len(rest) != 4 || rest[2] != "--output" {
			return fmt.Errorf("--output PATH")
		}
		if !validID(rest[1]) {
			return fmt.Errorf("invalid UUID")
		}
		return download(ctx, client, endpoint, rest[1], rest[3], out)
	default:
		return fmt.Errorf("unknown command %q", rest[0])
	}
}


func validID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}


func check(res *http.Response) error {
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	return fmt.Errorf("HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(b)))
}


func printJSON(res *http.Response, out io.Writer) error {
	if e := check(res); e != nil {
		return e
	}
	var value any
	if e := json.NewDecoder(res.Body).Decode(&value); e != nil {
		return e
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}


func requestJSON(ctx context.Context, c *http.Client, method, endpoint string, out io.Writer) error {
	req, e := http.NewRequestWithContext(ctx, method, endpoint, nil)
	if e != nil {
		return e
	}
	res, e := c.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	return printJSON(res, out)
}


func upload(ctx context.Context, c *http.Client, base, path string, out io.Writer) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return e
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("upload requires a regular file")
	}
	reader, writer := io.Pipe()
	mw := multipart.NewWriter(writer)
	contentType := mw.FormDataContentType()
	done := make(chan error, 1)
	go func() {
		header := textproto.MIMEHeader{}
		header.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": filepath.Base(path)}))
		typ := mime.TypeByExtension(filepath.Ext(path))
		if typ == "" {
			typ = "application/octet-stream"
		}
		header.Set("Content-Type", typ)
		part, err := mw.CreatePart(header)
		if err == nil {
			_, err = io.Copy(part, f)
		}
		if err == nil {
			err = mw.Close()
		}
		writer.CloseWithError(err)
		done <- err
	}()
	defer func() { reader.Close(); <-done }()
	req, e := http.NewRequestWithContext(ctx, "POST", base+"/api/v1/files", reader)
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", contentType)
	res, e := c.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	return printJSON(res, out)
}


func download(ctx context.Context, c *http.Client, base, id, path string, out io.Writer) error {
	if _, e := os.Lstat(path); e == nil {
		return fmt.Errorf("output already exists: %s", path)
	} else if !os.IsNotExist(e) {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, "GET", base+"/api/v1/files/"+id, nil)
	if e != nil {
		return e
	}
	res, e := c.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if e = check(res); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".download-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	n, e := io.Copy(f, res.Body)
	if e != nil {
		return e
	}
	if res.ContentLength >= 0 && n != res.ContentLength {
		return fmt.Errorf("incomplete download")
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Link(f.Name(), path); e != nil {
		return e
	}
	_, e = fmt.Fprintf(out, "Saved %d bytes to %s\n", n, path)
	return e
}
