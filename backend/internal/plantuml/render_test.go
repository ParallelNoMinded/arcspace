package plantuml

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestRenderWithCacheAvoidsRepeatedProcessStart(t *testing.T) {
	cache := newRenderCache(2, 1024)
	var calls int
	render := func(context.Context, string, string) ([]byte, error) {
		calls++
		return []byte("<svg/>"), nil
	}
	for range 2 {
		if _, err := renderWithCache(context.Background(), cache, "@startuml\nA -> B\n@enduml", "svg", render); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("renderer calls = %d, want 1", calls)
	}
}

func TestRenderWithCacheJoinsConcurrentRequests(t *testing.T) {
	cache := newRenderCache(2, 1024)
	started := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	var calls int
	render := func(context.Context, string, string) ([]byte, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		close(started)
		<-release
		return []byte("<svg/>"), nil
	}

	done := make(chan error, 2)
	go func() { _, err := renderWithCache(context.Background(), cache, "same", "svg", render); done <- err }()
	<-started
	go func() { _, err := renderWithCache(context.Background(), cache, "same", "svg", render); done <- err }()
	close(release)
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Fatalf("renderer calls = %d, want 1", calls)
	}
}

func TestRenderCacheStoresSuccessfulRender(t *testing.T) {
	cache := newRenderCache(2, 1024)
	key := renderCacheKey("@startuml\nA -> B\n@enduml", "svg")
	call, leader := cache.start(key)
	if !leader {
		t.Fatal("first request must render")
	}
	cache.finish(key, call, []byte("<svg/>"), nil)

	got, ok := cache.get(key)
	if !ok || string(got) != "<svg/>" {
		t.Fatalf("cache value = %q, found = %v", got, ok)
	}
	got[0] = 'X'
	again, _ := cache.get(key)
	if string(again) != "<svg/>" {
		t.Fatalf("cached value was mutated through caller: %q", again)
	}
}

func TestRenderCacheDoesNotStoreFailure(t *testing.T) {
	cache := newRenderCache(2, 1024)
	key := renderCacheKey("broken", "svg")
	call, _ := cache.start(key)
	cache.finish(key, call, nil, errors.New("syntax error"))
	if _, ok := cache.get(key); ok {
		t.Fatal("failed render must not be cached")
	}
}

func TestRenderCacheMergesConcurrentRequest(t *testing.T) {
	cache := newRenderCache(2, 1024)
	key := renderCacheKey("@startuml\nA -> B\n@enduml", "svg")
	first, leader := cache.start(key)
	if !leader {
		t.Fatal("first request must be leader")
	}
	second, secondLeader := cache.start(key)
	if secondLeader || second != first {
		t.Fatal("same render must share one in-flight call")
	}
	cache.finish(key, first, []byte("<svg/>"), nil)

	<-second.done
	if string(second.value) != "<svg/>" || second.err != nil {
		t.Fatalf("shared result = %q, %v", second.value, second.err)
	}
}

func TestRenderCacheEvictsLeastRecentlyUsed(t *testing.T) {
	cache := newRenderCache(1, 1024)
	firstKey := renderCacheKey("first", "svg")
	secondKey := renderCacheKey("second", "svg")
	first, _ := cache.start(firstKey)
	cache.finish(firstKey, first, []byte("first"), nil)
	second, _ := cache.start(secondKey)
	cache.finish(secondKey, second, []byte("second"), nil)

	if _, ok := cache.get(firstKey); ok {
		t.Fatal("least recently used result must be evicted")
	}
	if got, ok := cache.get(secondKey); !ok || string(got) != "second" {
		t.Fatalf("newest cache value = %q, found = %v", got, ok)
	}
}
