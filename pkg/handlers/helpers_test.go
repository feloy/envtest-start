package handlers

import (
	"time"

	"github.com/feloy/envtest-start/pkg/logstore"
)

func newTestHandler() (Interface, logstore.Interface) {
	s := logstore.New()
	return New(s), s
}

var testKey = logstore.ContainerKey{Namespace: "default", PodName: "mypod", ContainerName: "app"}

func inject(s logstore.Interface, key logstore.ContainerKey, lines []string) {
	now := time.Now()
	entries := make([]logstore.LogEntry, len(lines))
	for i, l := range lines {
		entries[i] = logstore.LogEntry{Timestamp: now.Add(time.Duration(i) * time.Second), Line: l}
	}
	s.Append(key, entries, false)
}
