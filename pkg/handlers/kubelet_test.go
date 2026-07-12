package handlers

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/feloy/envtest-start/pkg/logstore"
)

func TestContainerLogs_BasicFetch(t *testing.T) {
	h, s := newTestHandler()
	inject(s, testKey, []string{"hello", "world"})

	req := httptest.NewRequest("GET", "/containerLogs/default/mypod/app", nil)
	w := httptest.NewRecorder()
	h.KubeletHandler().ServeHTTP(w, req)

	body := w.Body.String()
	if body != "hello\nworld\n" {
		t.Fatalf("body = %q, want %q", body, "hello\nworld\n")
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/plain" {
		t.Errorf("Content-Type = %q, want text/plain", ct)
	}
}

func TestContainerLogs_Empty(t *testing.T) {
	h, _ := newTestHandler()
	req := httptest.NewRequest("GET", "/containerLogs/default/mypod/app", nil)
	w := httptest.NewRecorder()
	h.KubeletHandler().ServeHTTP(w, req)

	if w.Body.Len() != 0 {
		t.Fatalf("expected empty body, got %q", w.Body.String())
	}
}

func TestContainerLogs_Previous(t *testing.T) {
	h, s := newTestHandler()
	now := time.Now()
	s.Append(testKey, []logstore.LogEntry{{Timestamp: now, Line: "prev-line"}}, true)

	req := httptest.NewRequest("GET", "/containerLogs/default/mypod/app?previous=true", nil)
	w := httptest.NewRecorder()
	h.KubeletHandler().ServeHTTP(w, req)

	if got := w.Body.String(); got != "prev-line\n" {
		t.Fatalf("body = %q, want %q", got, "prev-line\n")
	}
}

func TestContainerLogs_TailLines(t *testing.T) {
	h, s := newTestHandler()
	inject(s, testKey, []string{"a", "b", "c", "d", "e"})

	req := httptest.NewRequest("GET", "/containerLogs/default/mypod/app?tailLines=2", nil)
	w := httptest.NewRecorder()
	h.KubeletHandler().ServeHTTP(w, req)

	if got := w.Body.String(); got != "d\ne\n" {
		t.Fatalf("body = %q, want %q", got, "d\ne\n")
	}
}

func TestContainerLogs_SinceSeconds(t *testing.T) {
	h, s := newTestHandler()
	now := time.Now()
	s.Append(testKey, []logstore.LogEntry{
		{Timestamp: now.Add(-10 * time.Second), Line: "old"},
		{Timestamp: now, Line: "recent"},
	}, false)

	req := httptest.NewRequest("GET", "/containerLogs/default/mypod/app?sinceSeconds=5", nil)
	w := httptest.NewRecorder()
	h.KubeletHandler().ServeHTTP(w, req)

	if got := w.Body.String(); got != "recent\n" {
		t.Fatalf("body = %q, want %q", got, "recent\n")
	}
}

func TestContainerLogs_Timestamps(t *testing.T) {
	h, s := newTestHandler()
	ts := time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)
	s.Append(testKey, []logstore.LogEntry{{Timestamp: ts, Line: "hello"}}, false)

	req := httptest.NewRequest("GET", "/containerLogs/default/mypod/app?timestamps=true", nil)
	w := httptest.NewRecorder()
	h.KubeletHandler().ServeHTTP(w, req)

	want := "2024-01-15T10:30:00Z hello\n"
	if got := w.Body.String(); got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
}

func TestContainerLogs_Follow(t *testing.T) {
	h, s := newTestHandler()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := httptest.NewRequest("GET", "/containerLogs/default/mypod/app?follow=true", nil).WithContext(ctx)
	w := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		h.KubeletHandler().ServeHTTP(w, req)
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)
	inject(s, testKey, []string{"streamed"})
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-done

	if got := w.Body.String(); !strings.Contains(got, "streamed\n") {
		t.Fatalf("body = %q, should contain %q", got, "streamed\n")
	}
}

func TestContainerLogs_FollowIgnoredWhenPrevious(t *testing.T) {
	h, s := newTestHandler()
	now := time.Now()
	s.Append(testKey, []logstore.LogEntry{{Timestamp: now, Line: "prev"}}, true)

	req := httptest.NewRequest("GET", "/containerLogs/default/mypod/app?follow=true&previous=true", nil)
	w := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		h.KubeletHandler().ServeHTTP(w, req)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("handler should return immediately when previous=true, even with follow=true")
	}
}
