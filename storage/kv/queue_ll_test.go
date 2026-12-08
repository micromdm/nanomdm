package kv

import (
	"context"
	"testing"

	"github.com/micromdm/nanolib/storage/kv/kvmap"
)

func TestQueueUnlinkTailClearsPrevNext(t *testing.T) {
	ctx := context.Background()
	b := kvmap.New()
	q := newQueue(b, "enroll-1", "queue")

	// Queue: S -> A -> P
	for _, id := range []string{"S", "A", "P"} {
		if err := q.enqueue(ctx, id); err != nil {
			t.Fatalf("enqueue %s: %v", id, err)
		}
	}

	// Unlink middle item A: S -> P
	if err := q.unlink(ctx, "A"); err != nil {
		t.Fatalf("unlink A: %v", err)
	}

	// Unlink tail item P: only S should remain, with no next pointer.
	if err := q.unlink(ctx, "P"); err != nil {
		t.Fatalf("unlink P: %v", err)
	}

	first, err := q.getFirst(ctx)
	if err != nil {
		t.Fatalf("getFirst: %v", err)
	}
	if first != "S" {
		t.Fatalf("expected first=S, got %q", first)
	}

	last, err := q.getLast(ctx)
	if err != nil {
		t.Fatalf("getLast: %v", err)
	}
	if last != "S" {
		t.Fatalf("expected last=S, got %q", last)
	}

	next, err := q.getNext(ctx, "S")
	if err != nil {
		t.Fatalf("getNext(S): %v", err)
	}
	if next != "" {
		t.Fatalf("expected S.next to be empty after unlinking tail P, got %q", next)
	}
}

func TestQueueUnlinkAlreadyUnlinkedPreservesHead(t *testing.T) {
	ctx := context.Background()
	b := kvmap.New()
	q := newQueue(b, "enroll-2", "queue")

	for _, id := range []string{"S", "P"} {
		if err := q.enqueue(ctx, id); err != nil {
			t.Fatalf("enqueue %s: %v", id, err)
		}
	}

	if err := q.unlink(ctx, "P"); err != nil {
		t.Fatalf("first unlink P: %v", err)
	}
	// A duplicate unlink of already-unlinked P must not wipe first/last for S.
	if err := q.unlink(ctx, "P"); err != nil {
		t.Fatalf("second unlink P: %v", err)
	}

	first, err := q.getFirst(ctx)
	if err != nil {
		t.Fatalf("getFirst: %v", err)
	}
	if first != "S" {
		t.Fatalf("expected first=S, got %q", first)
	}

	last, err := q.getLast(ctx)
	if err != nil {
		t.Fatalf("getLast: %v", err)
	}
	if last != "S" {
		t.Fatalf("expected last=S, got %q", last)
	}
}
