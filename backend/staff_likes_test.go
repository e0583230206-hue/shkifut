package main

import (
	"context"
	"testing"
)

// One like per person per message; the count, "mine" and the names follow the set.
func TestStaffLikesOf(t *testing.T) {
	ctx := context.Background()
	id := "9900001"
	key := staffLikesKey(id)
	rdb.Del(ctx, key)
	defer rdb.Del(ctx, key)

	if l := staffLikesOf(ctx, id, "a@x.test"); l.Count != 0 || l.Mine || len(l.Names) != 0 {
		t.Fatalf("empty: %+v", l)
	}
	rdb.SAdd(ctx, key, "a@x.test", "b@x.test")
	rdb.SAdd(ctx, key, "a@x.test") // the same person again: still one
	if l := staffLikesOf(ctx, id, "a@x.test"); l.Count != 2 || !l.Mine || len(l.Names) != 2 {
		t.Fatalf("two likes, one mine: %+v", l)
	}
	if l := staffLikesOf(ctx, id, "c@x.test"); l.Mine {
		t.Fatalf("c did not like: %+v", l)
	}
}
