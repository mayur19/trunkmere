package refs

import (
	"context"
	"errors"
	"sync"
	"testing"

	"trunkmere/internal/hashid"
)

func id(s string) hashid.ID { return hashid.Of(hashid.KindChangeset, []byte(s)) }

func TestCompareAndSwap(t *testing.T) {
	ctx := context.Background()
	m := NewMemory()
	if _, err := m.CompareAndSwap(ctx, "main", hashid.Zero, id("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := m.CompareAndSwap(ctx, "main", hashid.Zero, id("b")); !errors.Is(err, ErrStale) {
		t.Fatalf("second create: %v", err)
	}
	if _, err := m.CompareAndSwap(ctx, "main", id("a"), id("b")); err != nil {
		t.Fatal(err)
	}
	got, v, _ := m.Get(ctx, "main")
	if got != id("b") || v != 2 {
		t.Fatalf("got %s v%d", got.Short(), v)
	}
	if _, err := m.CompareAndSwap(ctx, "feature/x", hashid.Zero, id("a")); !errors.Is(err, ErrBadName) {
		t.Fatalf("feature ref accepted: %v", err)
	}
	if _, _, err := m.Get(ctx, "release/1.0"); !errors.Is(err, ErrNotFound) {
		t.Fatal("missing ref found")
	}
}

// Exactly one of many racing swaps from the same old value may win.
func TestRacingSwaps(t *testing.T) {
	ctx := context.Background()
	m := NewMemory()
	m.CompareAndSwap(ctx, "main", hashid.Zero, id("base"))
	var wg sync.WaitGroup
	var mu sync.Mutex
	wins := 0
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := m.CompareAndSwap(ctx, "main", id("base"), id(string(rune('a'+i%26))+string(rune(i)))); err == nil {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("%d swaps won", wins)
	}
}
