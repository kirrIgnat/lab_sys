package file

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"storage/internal/id"
	"storage/internal/storage"
	"time"
)

type Service struct {
	Repo     FileRepository
	Storage  storage.StorageClient
	Selector storage.NodeSelector
	Nodes    []storage.StorageNode
}


func (s *Service) Upload(ctx context.Context, name, contentType string, size int64, r io.Reader) (*File, error) {
	fileID, e := id.New()
	if e != nil {
		return nil, e
	}
	n, e := s.Selector.Select(s.Nodes)
	if e != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, e)
	}
	if e = s.Storage.Health(ctx, n); e != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, e)
	}
	f := File{ID: fileID, Name: name, ContentType: contentType, Size: size, StorageNode: n.ID, CreatedAt: time.Now().UTC()}
	if e = s.Repo.Create(ctx, f); e != nil {
		return nil, e
	}
	if e = s.Storage.Upload(ctx, n, fileID, r); e != nil {
		slog.Warn("pending upload retained for cleanup", "file_id", fileID, "node", n.ID, "error", e)
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, e)
	}
	if e = s.Repo.Activate(ctx, fileID); e != nil {
		check, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if saved, err := s.Repo.GetByID(check, fileID); err == nil {
			return saved, nil
		}
		return nil, e
	}
	slog.Info("file stored", "file_id", fileID, "node", n.ID, "bytes", size)
	return &f, nil
}


func (s *Service) node(name string) (storage.StorageNode, error) {
	for _, n := range s.Nodes {
		if n.ID == name {
			return n, nil
		}
	}
	return storage.StorageNode{}, ErrUnavailable
}


func (s *Service) List(ctx context.Context) ([]File, error) { return s.Repo.List(ctx) }


func (s *Service) Download(ctx context.Context, id string) (*File, io.ReadCloser, error) {
	f, e := s.Repo.GetByID(ctx, id)
	if e != nil {
		return nil, nil, e
	}
	n, e := s.node(f.StorageNode)
	if e != nil {
		return nil, nil, e
	}
	r, e := s.Storage.Download(ctx, n, id)
	if e != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrUnavailable, e)
	}
	return f, r, nil
}


func (s *Service) clean(ctx context.Context, f File) error {
	n, e := s.node(f.StorageNode)
	if e != nil {
		return e
	}
	if e = s.Storage.Delete(ctx, n, f.ID); e != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, e)
	}
	return s.Repo.Delete(ctx, f.ID)
}


func (s *Service) Delete(ctx context.Context, id string) error {
	f, e := s.Repo.BeginDelete(ctx, id)
	if e != nil {
		return e
	}
	return s.clean(ctx, *f)
}


func (s *Service) Reconcile(ctx context.Context, cutoff time.Time) error {
	files, e := s.Repo.ClaimCleanup(ctx, cutoff)
	if e != nil {
		return e
	}
	for _, f := range files {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e = s.clean(ctx, f); e != nil {
			slog.Warn("cleanup will retry", "file_id", f.ID, "error", e)
		}
	}
	return nil
}


func (s *Service) RunCleanup(ctx context.Context) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		cycle, cancel := context.WithTimeout(ctx, 20*time.Second)
		e := s.Reconcile(cycle, time.Now().Add(-15*time.Minute))
		cancel()
		if e != nil && ctx.Err() == nil {
			slog.Warn("reconcile failed", "error", e)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
