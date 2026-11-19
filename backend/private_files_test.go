package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Regression for the private-file rule: a private file is seen only by its uploader, by staff,
// and by the owner of the conversation it is attached to. Nobody else, and nothing public.
func TestPrivateFileVisibility(t *testing.T) {
	ctx := context.Background()
	readerA := Session{ID: "pf-reader-a", Email: "pf-reader-a@example.test"}
	readerB := Session{ID: "pf-reader-b", Email: "pf-reader-b@example.test"}
	staff := Session{ID: "pf-staff", Email: "pf-staff@example.test"}
	report := "report:9400001"
	files := map[string]map[string]any{
		"9400000000000000000000000000001a": {"owner": readerA.ID, "attached": ""},
		"9400000000000000000000000000002a": {"owner": readerA.ID, "attached": report},
		"9400000000000000000000000000003a": {"owner": staff.ID, "attached": ""},
	}
	rdb.HSet(ctx, report, map[string]any{"id": 9400001, "reporterId": readerA.ID, "reason": "pf test", "createdAt": "2026-11-19T10:00:00Z"})
	rdb.ZAdd(ctx, "reports:list", redis.Z{Score: 9400001 + 4102444800, Member: report})
	for id, meta := range files {
		rdb.HSet(ctx, privateFileKey(id), meta)
	}
	defer func() {
		rdb.Del(ctx, report)
		rdb.ZRem(ctx, "reports:list", report)
		for id := range files {
			rdb.Del(ctx, privateFileKey(id))
		}
	}()

	get := func(id string) map[string]string {
		m, _ := rdb.HGetAll(ctx, privateFileKey(id)).Result()
		return m
	}
	cases := []struct {
		name  string
		s     Session
		staff bool
		file  string
		want  bool
	}{
		{"uploader sees own unattached file", readerA, false, "9400000000000000000000000000001a", true},
		{"other reader does not see it", readerB, false, "9400000000000000000000000000001a", false},
		{"owner of the conversation sees the file attached to it", readerA, false, "9400000000000000000000000000002a", true},
		{"other reader does not see a file attached to someone else's report", readerB, false, "9400000000000000000000000000002a", false},
		{"staff sees any private file", staff, true, "9400000000000000000000000000001a", true},
		{"a reader does not see staff's upload", readerB, false, "9400000000000000000000000000003a", false},
		{"anonymous (no session) sees nothing", Session{}, false, "9400000000000000000000000000001a", false},
	}
	for _, c := range cases {
		if got := canViewPrivateFile(ctx, c.s, c.staff, get(c.file)); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}

	// attaching: a person can only send files he uploaded himself, and a file is tied to one conversation only
	if err := checkPrivateFilesOwned(ctx, readerB, "x [image-embedded#](/api/my/files/9400000000000000000000000000001a)"); err == nil {
		t.Error("reader B attached reader A's file")
	}
	if err := checkPrivateFilesOwned(ctx, readerA, "x [image-embedded#](/api/my/files/9400000000000000000000000000002a)"); err == nil {
		t.Error("a file already attached to a conversation was attached again")
	}
	if err := checkPrivateFilesOwned(ctx, readerA, "x [image-embedded#](/api/my/files/9400000000000000000000000000001a)"); err != nil {
		t.Errorf("reader A's own unattached file was refused: %v", err)
	}
}

// Regression for the cleanup: an unused upload older than a week goes; a file in a conversation never does;
// a recent unused upload stays. Without PRIVATE_FILES_CLEANUP=on (apply=false) nothing is removed.
func TestPrivateUploadCleanup(t *testing.T) {
	ctx := context.Background()
	oldRoot := rootUploadPath
	rootUploadPath = t.TempDir() + "/"
	defer func() { rootUploadPath = oldRoot }()
	if err := os.MkdirAll(privateFileDir(), 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	orphan := "7a00000000000000000000000000000a"
	linked := "7a00000000000000000000000000000b"
	recent := "7a00000000000000000000000000000c"
	for id, age := range map[string]time.Duration{orphan: 10 * 24 * time.Hour, linked: 10 * 24 * time.Hour, recent: time.Hour} {
		os.WriteFile(privateFilePath(id), []byte("x"), 0600)
		rdb.HSet(ctx, privateFileKey(id), "owner", "pf-cleanup", "attached", "")
		rdb.ZAdd(ctx, "pfile:pending", redis.Z{Score: float64(now.Add(-age).Unix()), Member: id})
	}
	rdb.HSet(ctx, privateFileKey(linked), "attached", "report:9400999")
	defer func() {
		for _, id := range []string{orphan, linked, recent} {
			rdb.Del(ctx, privateFileKey(id))
			rdb.ZRem(ctx, "pfile:pending", id)
		}
	}()

	// dry run: counts, removes nothing
	if n, err := cleanupPrivateUploads(ctx, now, false); err != nil || n != 1 {
		t.Fatalf("dry run: found %d (err %v), want 1", n, err)
	}
	if _, err := os.Stat(privateFilePath(orphan)); err != nil {
		t.Fatal("dry run removed a file")
	}

	// apply must fail closed; even an old unused upload stays untouched.
	if _, err := cleanupPrivateUploads(ctx, now, true); err != errPrivateCleanupDisabled {
		t.Fatalf("deletion must be disabled, got %v", err)
	}
	if _, err := os.Stat(privateFilePath(orphan)); err != nil {
		t.Error("disabled cleanup removed an upload")
	}
	if _, err := os.Stat(privateFilePath(linked)); err != nil {
		t.Error("a file that is in a conversation was removed")
	}
	if _, err := os.Stat(privateFilePath(recent)); err != nil {
		t.Error("a recent unused upload was removed")
	}
}

// A report can carry this person's own files: they become links in the report text, and nobody else's file is accepted.
func TestReportFileLines(t *testing.T) {
	ctx := context.Background()
	owner := Session{ID: "pf-report-owner", Email: "pf-report-owner@example.test"}
	other := Session{ID: "pf-report-other", Email: "pf-report-other@example.test"}
	mine := "9500000000000000000000000000000a"
	theirs := "9500000000000000000000000000000b"
	rdb.HSet(ctx, privateFileKey(mine), map[string]any{"owner": owner.ID, "attached": "", "name": "photo.png", "mime": "image/png"})
	rdb.HSet(ctx, privateFileKey(theirs), map[string]any{"owner": other.ID, "attached": "", "name": "x.pdf", "mime": "application/pdf"})
	defer func() {
		rdb.Del(ctx, privateFileKey(mine), privateFileKey(theirs))
	}()

	lines, err := privateFileEmbedLines(ctx, owner, []string{mine})
	if err != nil {
		t.Fatalf("own file refused: %v", err)
	}
	if !strings.Contains(lines, "[image-embedded#](/api/my/files/"+mine+")") {
		t.Errorf("image line missing: %q", lines)
	}
	if _, err := privateFileEmbedLines(ctx, owner, []string{theirs}); err == nil {
		t.Error("another person's file was accepted for a report")
	}
	if _, err := privateFileEmbedLines(ctx, owner, []string{"not-an-id"}); err == nil {
		t.Error("a malformed id was accepted")
	}
	if got, err := privateFileEmbedLines(ctx, owner, nil); err != nil || got != "" {
		t.Errorf("no files should give an empty result, got %q (%v)", got, err)
	}
}

// No Redis or filesystem call is needed: even a cancelled context cannot enable deletion.
func TestPrivateCleanupApplyDisabled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if n, err := cleanupPrivateUploads(ctx, time.Now(), true); n != 0 || err != errPrivateCleanupDisabled {
		t.Fatalf("got %d, %v", n, err)
	}
}
