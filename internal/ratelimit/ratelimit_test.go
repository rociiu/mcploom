package ratelimit

import (
	"context"
	"testing"
	"time"
)

func TestMemoryAllowsUpToLimitThenDenies(t *testing.T) {
	m := NewMemory()
	rule := Rule{Limit: 2, Window: time.Minute}
	ctx := context.Background()

	if !m.Allow(ctx, "a", rule) {
		t.Fatal("1st request should be allowed")
	}
	if !m.Allow(ctx, "a", rule) {
		t.Fatal("2nd request should be allowed")
	}
	if m.Allow(ctx, "a", rule) {
		t.Fatal("3rd request should be denied")
	}
}

func TestMemoryKeysAreIndependent(t *testing.T) {
	m := NewMemory()
	rule := Rule{Limit: 1, Window: time.Minute}
	ctx := context.Background()

	if !m.Allow(ctx, "a", rule) {
		t.Fatal("key a first request should be allowed")
	}
	if !m.Allow(ctx, "b", rule) {
		t.Fatal("key b must not be affected by key a")
	}
	if m.Allow(ctx, "a", rule) {
		t.Fatal("key a should now be over limit")
	}
}

func TestMemoryWindowResets(t *testing.T) {
	m := NewMemory()
	rule := Rule{Limit: 1, Window: 40 * time.Millisecond}
	ctx := context.Background()

	if !m.Allow(ctx, "a", rule) {
		t.Fatal("first request should be allowed")
	}
	if m.Allow(ctx, "a", rule) {
		t.Fatal("second request in window should be denied")
	}
	time.Sleep(60 * time.Millisecond)
	if !m.Allow(ctx, "a", rule) {
		t.Fatal("request after window reset should be allowed")
	}
}

func TestMemoryUnlimitedWhenLimitZero(t *testing.T) {
	m := NewMemory()
	rule := Rule{Limit: 0, Window: time.Minute}
	for i := 0; i < 1000; i++ {
		if !m.Allow(context.Background(), "a", rule) {
			t.Fatalf("limit<=0 means unlimited, denied at %d", i)
		}
	}
}
