package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/feloy/envtest-start/pkg/logstore"
)

type Interface interface {
	KubeletHandler() http.Handler
	ManagementHandler() http.Handler
}

type handlers struct {
	store logstore.Interface
	execs execHistory
}

func New(s logstore.Interface) Interface {
	return &handlers{store: s, execs: execHistory{calls: make(map[execTarget][]execCall)}}
}

func (h *handlers) KubeletHandler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /containerLogs/{namespace}/{podname}/{containername}", h.containerLogsHandler())
	mux.HandleFunc("GET /exec/{namespace}/{podname}/{containername}", h.exec)
	mux.HandleFunc("POST /exec/{namespace}/{podname}/{containername}", h.exec)
	return mux
}

func (h *handlers) containerLogsHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := logstore.ContainerKey{
			Namespace:     r.PathValue("namespace"),
			PodName:       r.PathValue("podname"),
			ContainerName: r.PathValue("containername"),
		}

		follow := r.URL.Query().Get("follow") == "true"
		previous := r.URL.Query().Get("previous") == "true"
		tailLinesStr := r.URL.Query().Get("tailLines")
		sinceSecondsStr := r.URL.Query().Get("sinceSeconds")
		timestamps := r.URL.Query().Get("timestamps") == "true"

		entries := h.store.Get(key, previous)

		if sinceSecondsStr != "" {
			if n, err := strconv.Atoi(sinceSecondsStr); err == nil && n > 0 {
				cutoff := time.Now().Add(-time.Duration(n) * time.Second)
				filtered := entries[:0:0]
				for _, e := range entries {
					if !e.Timestamp.Before(cutoff) {
						filtered = append(filtered, e)
					}
				}
				entries = filtered
			}
		}

		if tailLinesStr != "" {
			if n, err := strconv.Atoi(tailLinesStr); err == nil && n >= 0 && n < len(entries) {
				entries = entries[len(entries)-n:]
			}
		}

		w.Header().Set("Content-Type", "text/plain")
		flusher, _ := w.(http.Flusher)

		for _, entry := range entries {
			writeLine(w, entry, timestamps)
			if flusher != nil {
				flusher.Flush()
			}
		}

		if !follow || previous {
			return
		}

		ch, unsubscribe := h.store.Subscribe(key)
		defer unsubscribe()

		for {
			select {
			case entry, ok := <-ch:
				if !ok {
					return
				}
				writeLine(w, entry, timestamps)
				if flusher != nil {
					flusher.Flush()
				}
			case <-r.Context().Done():
				return
			}
		}
	})
}

func writeLine(w http.ResponseWriter, entry logstore.LogEntry, timestamps bool) {
	line := entry.Line
	if timestamps {
		line = entry.Timestamp.Format(time.RFC3339Nano) + " " + line
	}
	fmt.Fprintf(w, "%s\n", line)
}
