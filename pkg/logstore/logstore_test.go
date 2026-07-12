package logstore

import (
	"sync"
	"testing"
	"time"
)

var testKey = ContainerKey{Namespace: "default", PodName: "pod1", ContainerName: "app"}

func entries(lines ...string) []LogEntry {
	now := time.Now()
	out := make([]LogEntry, len(lines))
	for i, l := range lines {
		out[i] = LogEntry{Timestamp: now.Add(time.Duration(i) * time.Second), Line: l}
	}
	return out
}

func TestAppendAndGet_Current(t *testing.T) {
	s := New()
	s.Append(testKey, entries("a", "b"), false)

	got := s.Get(testKey, false)
	if len(got) != 2 || got[0].Line != "a" || got[1].Line != "b" {
		t.Fatalf("Get(current) = %v, want [a, b]", got)
	}

	if prev := s.Get(testKey, true); len(prev) != 0 {
		t.Fatalf("Get(previous) should be empty, got %v", prev)
	}
}

func TestAppendAndGet_Previous(t *testing.T) {
	s := New()
	s.Append(testKey, entries("old"), true)

	if cur := s.Get(testKey, false); len(cur) != 0 {
		t.Fatalf("Get(current) should be empty, got %v", cur)
	}

	got := s.Get(testKey, true)
	if len(got) != 1 || got[0].Line != "old" {
		t.Fatalf("Get(previous) = %v, want [old]", got)
	}
}

func TestAppend_Accumulates(t *testing.T) {
	s := New()
	s.Append(testKey, entries("a"), false)
	s.Append(testKey, entries("b", "c"), false)

	got := s.Get(testKey, false)
	if len(got) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(got))
	}
}

func TestGet_ReturnsCopy(t *testing.T) {
	s := New()
	s.Append(testKey, entries("a"), false)

	got := s.Get(testKey, false)
	got[0].Line = "mutated"

	fresh := s.Get(testKey, false)
	if fresh[0].Line != "a" {
		t.Fatal("Get did not return a copy; mutation leaked into store")
	}
}

func TestGet_EmptyForUnknownKey(t *testing.T) {
	s := New()
	got := s.Get(testKey, false)
	if len(got) != 0 {
		t.Fatalf("expected empty slice, got %v", got)
	}
}

func TestClear_Current(t *testing.T) {
	s := New()
	s.Append(testKey, entries("a"), false)
	s.Clear(testKey, false)

	if got := s.Get(testKey, false); len(got) != 0 {
		t.Fatalf("Clear(current) did not clear, got %v", got)
	}
}

func TestClear_Previous(t *testing.T) {
	s := New()
	s.Append(testKey, entries("old"), true)
	s.Clear(testKey, true)

	if got := s.Get(testKey, true); len(got) != 0 {
		t.Fatalf("Clear(previous) did not clear, got %v", got)
	}
}

func TestClear_DoesNotAffectOtherStore(t *testing.T) {
	s := New()
	s.Append(testKey, entries("cur"), false)
	s.Append(testKey, entries("prev"), true)
	s.Clear(testKey, false)

	if got := s.Get(testKey, true); len(got) != 1 {
		t.Fatal("Clear(current) should not affect previous store")
	}
}

func TestSubscribe_ReceivesNewEntries(t *testing.T) {
	s := New()
	ch, unsub := s.Subscribe(testKey)
	defer unsub()

	s.Append(testKey, entries("hello"), false)

	select {
	case entry := <-ch:
		if entry.Line != "hello" {
			t.Fatalf("received %q, want %q", entry.Line, "hello")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for entry")
	}
}

func TestSubscribe_MultipleSubscribers(t *testing.T) {
	s := New()
	ch1, unsub1 := s.Subscribe(testKey)
	defer unsub1()
	ch2, unsub2 := s.Subscribe(testKey)
	defer unsub2()

	s.Append(testKey, entries("x"), false)

	for i, ch := range []<-chan LogEntry{ch1, ch2} {
		select {
		case entry := <-ch:
			if entry.Line != "x" {
				t.Fatalf("subscriber %d: got %q, want %q", i, entry.Line, "x")
			}
		case <-time.After(time.Second):
			t.Fatalf("subscriber %d: timed out", i)
		}
	}
}

func TestUnsubscribe_StopsDelivery(t *testing.T) {
	s := New()
	ch, unsub := s.Subscribe(testKey)
	unsub()

	s.Append(testKey, entries("after-unsub"), false)

	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("received entry after unsubscribe")
		}
	default:
	}
}

func TestSubscribe_DifferentKeys(t *testing.T) {
	s := New()
	key2 := ContainerKey{Namespace: "other", PodName: "pod2", ContainerName: "sidecar"}
	ch, unsub := s.Subscribe(testKey)
	defer unsub()

	s.Append(key2, entries("wrong-key"), false)

	select {
	case <-ch:
		t.Fatal("should not receive entries for a different key")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestConcurrency(t *testing.T) {
	s := New()
	var wg sync.WaitGroup

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.Append(testKey, entries("line"), false)
			s.Get(testKey, false)
			ch, unsub := s.Subscribe(testKey)
			s.Append(testKey, entries("line2"), false)
			unsub()
			_ = ch
		}()
	}
	wg.Wait()
}
