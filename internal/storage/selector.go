package storage

import (
	"errors"
	"sync"
)

var ErrUnavailable = errors.New("storage unavailable")
var ErrNotFound = errors.New("stored file not found")

type StorageNode struct {
	ID  string
	URL string
}


type NodeSelector interface {
	Select([]StorageNode) (StorageNode, error)
}


type RoundRobinSelector struct {
	mu   sync.Mutex
	next uint64
}


func (s *RoundRobinSelector) Select(nodes []StorageNode) (StorageNode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(nodes) == 0 {
		return StorageNode{}, ErrUnavailable
	}
	node := nodes[s.next%uint64(len(nodes))]
	s.next++
	return node, nil
}
