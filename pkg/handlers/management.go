package handlers

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/feloy/envtest-start/pkg/logstore"
)

func (h *handlers) ManagementHandler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST /inject/{namespace}/{podname}/{containername}", h.injectHandler())
	mux.Handle("DELETE /clear/{namespace}/{podname}/{containername}", h.clearHandler())
	mux.HandleFunc("GET /exec-calls/{namespace}/{podname}/{containername}", h.execs.list)
	mux.HandleFunc("DELETE /exec-calls/{namespace}/{podname}/{containername}", h.execs.clear)
	return mux
}

func (h *handlers) injectHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := logstore.ContainerKey{
			Namespace:     r.PathValue("namespace"),
			PodName:       r.PathValue("podname"),
			ContainerName: r.PathValue("containername"),
		}
		previous := r.URL.Query().Get("previous") == "true"

		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		lines := strings.Split(string(body), "\n")
		now := time.Now()
		var entries []logstore.LogEntry
		for _, line := range lines {
			if line == "" {
				continue
			}
			entries = append(entries, logstore.LogEntry{Timestamp: now, Line: line})
		}

		h.store.Append(key, entries, previous)

		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"injected":%d}`, len(entries))
	})
}

func (h *handlers) clearHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := logstore.ContainerKey{
			Namespace:     r.PathValue("namespace"),
			PodName:       r.PathValue("podname"),
			ContainerName: r.PathValue("containername"),
		}
		previous := r.URL.Query().Get("previous") == "true"

		h.store.Clear(key, previous)

		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"cleared":true}`)
	})
}
