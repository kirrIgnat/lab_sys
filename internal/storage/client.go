package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

type StorageClient interface {
	Health(context.Context, StorageNode) error
	Upload(context.Context, StorageNode, string, io.Reader) error
	Download(context.Context, StorageNode, string) (io.ReadCloser, error)
	Delete(context.Context, StorageNode, string) error
}


type Client struct{ http *http.Client }


func NewClient(timeout time.Duration) *Client {
	return &Client{http: &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}


func (c *Client) request(ctx context.Context, method string, node StorageNode, path string, body io.Reader) (*http.Response, error) {
	req, e := http.NewRequestWithContext(ctx, method, node.URL+path, body)
	if e != nil {
		return nil, e
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	res, e := c.http.Do(req)
	if e != nil {
		return nil, fmt.Errorf("%w: node %s: %v", ErrUnavailable, node.ID, e)
	}
	return res, nil
}


func finish(res *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	_ = res.Body.Close()
}


func (c *Client) Health(ctx context.Context, n StorageNode) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	res, e := c.request(ctx, http.MethodGet, n, "/health", nil)
	if e != nil {
		return e
	}
	defer finish(res)
	if res.StatusCode != 200 {
		return fmt.Errorf("%w: health %s HTTP %d", ErrUnavailable, n.ID, res.StatusCode)
	}
	return nil
}


func (c *Client) Upload(ctx context.Context, n StorageNode, id string, r io.Reader) error {
	res, e := c.request(ctx, http.MethodPut, n, "/internal/files/"+id, r)
	if e != nil {
		return e
	}
	defer finish(res)
	if res.StatusCode != 201 {
		return fmt.Errorf("%w: upload %s HTTP %d", ErrUnavailable, n.ID, res.StatusCode)
	}
	return nil
}


func (c *Client) Download(ctx context.Context, n StorageNode, id string) (io.ReadCloser, error) {
	res, e := c.request(ctx, http.MethodGet, n, "/internal/files/"+id, nil)
	if e != nil {
		return nil, e
	}
	if res.StatusCode == 200 {
		return res.Body, nil
	}
	finish(res)
	if res.StatusCode == 404 {
		return nil, ErrNotFound
	}
	return nil, fmt.Errorf("%w: download HTTP %d", ErrUnavailable, res.StatusCode)
}


func (c *Client) Delete(ctx context.Context, n StorageNode, id string) error {
	res, e := c.request(ctx, http.MethodDelete, n, "/internal/files/"+id, nil)
	if e != nil {
		return e
	}
	defer finish(res)
	if res.StatusCode != 200 && res.StatusCode != 404 {
		return fmt.Errorf("%w: delete HTTP %d", ErrUnavailable, res.StatusCode)
	}
	return nil
}
