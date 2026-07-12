package logstore

import (
	"sync"
	"time"
)

type ContainerKey struct {
	Namespace     string
	PodName       string
	ContainerName string
}

type LogEntry struct {
	Timestamp time.Time
	Line      string
}

type Interface interface {
	Append(key ContainerKey, entries []LogEntry, previous bool)
	Get(key ContainerKey, previous bool) []LogEntry
	Clear(key ContainerKey, previous bool)
	Subscribe(key ContainerKey) (ch <-chan LogEntry, unsubscribe func())
}

type logStore struct {
	mu       sync.RWMutex
	current  map[ContainerKey][]LogEntry
	previous map[ContainerKey][]LogEntry

	subMu sync.Mutex
	subs  map[ContainerKey][]chan LogEntry
}

func New() Interface {
	return &logStore{
		current:  make(map[ContainerKey][]LogEntry),
		previous: make(map[ContainerKey][]LogEntry),
		subs:     make(map[ContainerKey][]chan LogEntry),
	}
}

func (s *logStore) Append(key ContainerKey, entries []LogEntry, previous bool) {
	s.mu.Lock()
	m := s.current
	if previous {
		m = s.previous
	}
	m[key] = append(m[key], entries...)
	s.mu.Unlock()

	s.subMu.Lock()
	subs := make([]chan LogEntry, len(s.subs[key]))
	copy(subs, s.subs[key])
	s.subMu.Unlock()

	for _, ch := range subs {
		for _, entry := range entries {
			select {
			case ch <- entry:
			default:
			}
		}
	}
}

func (s *logStore) Get(key ContainerKey, previous bool) []LogEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := s.current
	if previous {
		m = s.previous
	}
	src := m[key]
	dst := make([]LogEntry, len(src))
	copy(dst, src)
	return dst
}

func (s *logStore) Clear(key ContainerKey, previous bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.current
	if previous {
		m = s.previous
	}
	delete(m, key)
}

func (s *logStore) Subscribe(key ContainerKey) (<-chan LogEntry, func()) {
	ch := make(chan LogEntry, 256)
	s.subMu.Lock()
	s.subs[key] = append(s.subs[key], ch)
	s.subMu.Unlock()

	unsubscribe := func() {
		s.subMu.Lock()
		defer s.subMu.Unlock()
		subs := s.subs[key]
		for i, sub := range subs {
			if sub == ch {
				s.subs[key] = append(subs[:i], subs[i+1:]...)
				close(ch)
				return
			}
		}
	}
	return ch, unsubscribe
}
