package file

import (
	"errors"
	"time"
)

var ErrNotFound = errors.New("file not found")
var ErrUnavailable = errors.New("file storage unavailable")

type File struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Size        int64     `json:"size"`
	ContentType string    `json:"content_type"`
	StorageNode string    `json:"storage_node"`
	CreatedAt   time.Time `json:"created_at"`
}
