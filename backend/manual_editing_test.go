package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// The save asks first only when someone else saved after the tool was opened (or another person's video render runs).
func TestManualConflict(t *testing.T) {
	str := func(s string) *string { return &s }
	saved := map[string]any{"type": "image", manualBlurMetaKey: map[string]any{"by": "a@x.test", "at": "2026-11-19T10:00:00Z"}}
	none := map[string]any{"type": "image"}

	cases := []struct {
		name   string
		meta   map[string]any
		user   string
		base   *string
		force  bool
		expect bool
	}{
		{"old client (no baseAt): no check", saved, "b@x.test", nil, false, false},
		{"nothing changed since opening", saved, "b@x.test", str("2026-11-19T10:00:00Z"), false, false},
		{"someone else saved meanwhile", saved, "b@x.test", str(""), false, true},
		{"someone else saved a newer one", saved, "b@x.test", str("2026-11-19T09:00:00Z"), false, true},
		{"my own earlier save is not a conflict", saved, "a@x.test", str(""), false, false},
		{"replace was chosen", saved, "b@x.test", str(""), true, false},
		{"nothing saved, nothing opened", none, "b@x.test", str(""), false, false},
	}
	for _, c := range cases {
		if _, _, got := manualConflict(c.meta, "f", c.user, c.base, c.force); got != c.expect {
			t.Errorf("%s: conflict=%v, want %v", c.name, got, c.expect)
		}
	}

	// a video render that someone else started and is still running
	id := "videoconflicttest"
	manualJobsMu.Lock()
	manualJobs[id] = &manualJob{ID: "j", By: "a@x.test", State: "rendering", Started: time.Now()}
	manualJobsMu.Unlock()
	defer func() { manualJobsMu.Lock(); delete(manualJobs, id); manualJobsMu.Unlock() }()
	video := map[string]any{"type": "video"}
	if _, _, got := manualConflict(video, id, "b@x.test", str(""), false); !got {
		t.Error("another person's running render should ask first")
	}
	if _, _, got := manualConflict(video, id, "a@x.test", str(""), false); got {
		t.Error("my own running render is not a conflict")
	}
}

// Old marks (no sign of life for longer than manualEditingAlive) are dropped when read.
func TestManualEditorsAlive(t *testing.T) {
	ctx := context.Background()
	id := "manualeditingtest0000000000000000000000"
	key := manualEditingKey(id)
	rdb.Del(ctx, key)
	defer rdb.Del(ctx, key)
	now := time.Now()
	fresh, _ := json.Marshal(manualEditor{Name: "A", Since: "2026-11-19T10:00:00Z", Seen: now.Unix()})
	old, _ := json.Marshal(manualEditor{Name: "B", Since: "2026-11-19T09:00:00Z", Seen: now.Add(-2 * manualEditingAlive).Unix()})
	rdb.HSet(ctx, key, "a@x.test", string(fresh), "b@x.test", string(old))
	eds := manualEditorsOf(ctx, id, now)
	if len(eds) != 1 || eds[0].Name != "A" {
		t.Fatalf("want only A, got %+v", eds)
	}
	if n, _ := rdb.HLen(ctx, key).Result(); n != 1 {
		t.Errorf("the old mark should be removed from the store, %d left", n)
	}
}
