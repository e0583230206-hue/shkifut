package main

// Tests of the list of known people (known_people.go). The pure ones run everywhere; the ones that use the store run only against
// a throwaway kvrocks (they write the "known_people" key):
//   KNOWN_TEST=1 REDIS_PROTOCOL=tcp REDIS_ADDR=127.0.0.1:16666 go test -run Known -v -count=1 .

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi"
)

func vec(seed float32) []float32 {
	v := make([]float32, knownPrintDims)
	for i := range v {
		v[i] = float32(math.Sin(float64(seed)*float64(i+1) + float64(seed)))
	}
	return v
}

func asJSONArray(v []float32) []any {
	out := make([]any, len(v))
	for i, x := range v {
		out[i] = float64(x)
	}
	return out
}

func TestKnownToPrint(t *testing.T) {
	if toPrint(asJSONArray(vec(1))) == nil {
		t.Fatal("a valid print was rejected")
	}
	if toPrint([]any{1.0, 2.0}) != nil {
		t.Fatal("a short print was accepted")
	}
	zero := make([]any, knownPrintDims)
	for i := range zero {
		zero[i] = 0.0
	}
	if toPrint(zero) != nil {
		t.Fatal("a zero print was accepted")
	}
	bad := asJSONArray(vec(1))
	bad[3] = "x"
	if toPrint(bad) != nil {
		t.Fatal("a print with a string was accepted")
	}
}

func TestKnownMenLike(t *testing.T) {
	him, other := vec(1), vec(7)
	people := []knownPerson{
		{ID: "him", Label: "man", Prints: [][]float32{him}},
		{ID: "other", Label: "man", Prints: [][]float32{other}},
		{ID: "w", Label: "woman", Prints: [][]float32{him}},
	}
	got := menLike(people, [][]float32{him})
	if len(got) != 1 || got[0] != "him" {
		t.Fatalf("menLike = %v, want [him] (a woman on the list is never in it)", got)
	}
	if c := maxCosine([][]float32{him}, [][]float32{him}); math.Abs(c-1) > 1e-6 {
		t.Fatalf("cosine of a print with itself = %v", c)
	}
}

func TestKnownCleanName(t *testing.T) {
	if got := cleanKnownName("  משה   כהן \n"); got != "משה כהן" {
		t.Fatalf("cleanKnownName = %q", got)
	}
	if got := cleanKnownName(strings.Repeat("א", 200)); len([]rune(got)) != knownMaxNameRunes {
		t.Fatalf("a long name was not cut: %d runes", len([]rune(got)))
	}
}

// With the flag on, a "known only" result is shown without review and a video does not wait for approval; with it off, nothing changes.
func TestKnownOnlySkipsTheWait(t *testing.T) {
	oldKnown, oldStrict, oldHold := knownPeopleOn, strictUntilReviewed, holdVideos
	t.Cleanup(func() { knownPeopleOn, strictUntilReviewed, holdVideos = oldKnown, oldStrict, oldHold })
	strictUntilReviewed, holdVideos = true, true
	img := map[string]any{"type": "image", "autoDecision": "regional", "autoReasons": []any{"likely_man"}, "autoKnownOnly": true}
	vid := map[string]any{"type": "video", "autoDecision": "regional", "autoReasons": []any{"likely_man"}, "autoKnownOnly": true,
		"holdRequired": true, "autoNeedsReview": true}

	knownPeopleOn = false
	if !strictUnreviewed(img) || !holdActive(vid) || !strictHidden(vid) {
		t.Fatal("with the flag off, a known-only result must still wait as before")
	}
	knownPeopleOn = true
	if strictUnreviewed(img) || holdActive(vid) || strictHidden(vid) {
		t.Fatal("with the flag on, a known-only result must not wait")
	}
	delete(img, "autoKnownOnly")
	delete(vid, "autoKnownOnly")
	if !strictUnreviewed(img) || !holdActive(vid) {
		t.Fatal("a result without known_only must still wait")
	}
	pending := map[string]any{"type": "video", "holdRequired": true} // not checked yet: held
	if !holdActive(pending) {
		t.Fatal("a video not checked yet must be held")
	}
}

// ---------- with the store ----------

func knownStore(t *testing.T) {
	t.Helper()
	if os.Getenv("KNOWN_TEST") != "1" || os.Getenv("REDIS_ADDR") != "127.0.0.1:16666" {
		t.Skip("set KNOWN_TEST=1 and REDIS_ADDR=127.0.0.1:16666 (a throwaway kvrocks) to run the store tests")
	}
	ctx := context.Background()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Skipf("no store: %v", err)
	}
	oldUp, oldBl, oldKnown, oldActor := rootUploadPath, rootBlurredPath, knownPeopleOn, knownActor
	rootUploadPath, rootBlurredPath, knownPeopleOn = t.TempDir(), t.TempDir(), true
	knownActor = func(*http.Request) string { return "tester@example.com" }
	rdb.Del(ctx, knownPeopleKey)
	t.Cleanup(func() {
		rdb.Del(ctx, knownPeopleKey)
		rootUploadPath, rootBlurredPath, knownPeopleOn, knownActor = oldUp, oldBl, oldKnown, oldActor
	})
}

// a checked file with a review grid: one figure "0:1,2,3,4" with the given prints, one "0:9,9,9,9" without a clear face
func knownFile(t *testing.T, id string, prints ...[]float32) {
	t.Helper()
	hash := strings.Repeat("ab", 32)
	meta := map[string]any{"id": id, "type": "image", "hash": hash, "moderation": "regional", "autoDecision": "regional",
		"autoKnownOnly": true}
	if err := os.MkdirAll(filepath.Dir(metadataPath(id)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeMetadata(id, meta); err != nil {
		t.Fatal(err)
	}
	var emb []any
	for _, p := range prints {
		emb = append(emb, asJSONArray(p))
	}
	grid := map[string]any{"level": "strict", "total": 2, "figures": []any{
		map[string]any{"key": "0:1,2,3,4", "crop": "0.jpg", "emb": emb},
		map[string]any{"key": "0:9,9,9,9", "crop": "1.jpg", "emb": []any{}},
	}}
	dir := filepath.Join(rootBlurredPath, reviewRelDir(hash))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(grid)
	if err := os.WriteFile(filepath.Join(dir, "figures.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func callKnown(t *testing.T, h http.HandlerFunc, method, path string, body any, params map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	data, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(data))
	rc := chi.NewRouteContext()
	for k, v := range params {
		rc.URLParams.Add(k, v)
	}
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rc))
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func TestKnownAddListAndRemove(t *testing.T) {
	knownStore(t)
	file := strings.Repeat("1", 40)
	knownFile(t, file, vec(1), vec(1.01))

	w := callKnown(t, addKnownPerson, "POST", "/", map[string]any{"fileId": file, "key": "0:1,2,3,4", "label": "man", "name": "  העיתונאי  א "}, nil)
	if w.Code != 200 {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	var p map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &p)
	if p["name"] != "העיתונאי א" || p["prints"].(float64) != 2 {
		t.Fatalf("added person = %v", p)
	}
	if w := callKnown(t, addKnownPerson, "POST", "/", map[string]any{"fileId": file, "key": "0:9,9,9,9", "label": "man", "name": "x"}, nil); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a figure without a clear face must be refused, got %d", w.Code)
	}
	if w := callKnown(t, addKnownPerson, "POST", "/", map[string]any{"fileId": file, "key": "0:1,2,3,4", "label": "maybe", "name": "x"}, nil); w.Code != 400 {
		t.Fatalf("a bad label must be refused, got %d", w.Code)
	}

	// the request to the service carries the prints; the page's list does not
	req := knownForRequest(context.Background())
	if len(req) != 1 || req[0]["label"] != "man" || len(req[0]["emb"].([][]float32)) != 2 {
		t.Fatalf("knownForRequest = %v", req)
	}
	lw := callKnown(t, getKnownPeople, "GET", "/", nil, nil)
	if strings.Contains(lw.Body.String(), "\"emb\"") || strings.Contains(lw.Body.String(), "0.84") {
		t.Fatal("the list sent to the page must not contain prints")
	}

	// the same figure again is not added twice; more pictures of him go to the same person
	id := p["id"].(string)
	w = callKnown(t, addKnownPerson, "POST", "/", map[string]any{"fileId": file, "key": "0:1,2,3,4", "personId": id}, nil)
	_ = json.Unmarshal(w.Body.Bytes(), &p)
	if p["prints"].(float64) != 2 {
		t.Fatalf("the same figure was added twice: %v", p)
	}
	if w := callKnown(t, addKnownPerson, "POST", "/", map[string]any{"fileId": file, "key": "0:1,2,3,4", "personId": id, "label": "woman"}, nil); w.Code != http.StatusConflict {
		t.Fatalf("adding a figure to a man as a woman must be refused, got %d", w.Code)
	}

	if w := callKnown(t, deleteKnownPerson, "DELETE", "/", nil, map[string]string{"id": id}); w.Code != 200 {
		t.Fatalf("delete: %d", w.Code)
	}
	if n, _ := rdb.HLen(context.Background(), knownPeopleKey).Result(); n != 0 {
		t.Fatalf("the person is still on the list")
	}
}

// Someone shown in a file is removed, or turns out to be a woman: the file is blurred at once (pending) and checked again.
func TestKnownRecheckAfterAChange(t *testing.T) {
	knownStore(t)
	ctx := context.Background()
	file := strings.Repeat("3", 40)
	knownFile(t, file, vec(2))
	w := callKnown(t, addKnownPerson, "POST", "/", map[string]any{"fileId": file, "key": "0:1,2,3,4", "label": "man", "name": "x"}, nil)
	var p map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &p)
	id := p["id"].(string)
	rememberKnownShown(ctx, file, []string{id})

	if n := recheckKnownShown([]string{id}); n != 1 {
		t.Fatalf("recheck touched %d files, want 1", n)
	}
	meta, _ := readMetadata(file)
	if metaString(meta, "moderation") != ModPending {
		t.Fatalf("the file must be blurred (pending) at once, got %q", metaString(meta, "moderation"))
	}
	if _, ok := meta["autoKnownOnly"]; ok {
		t.Fatal("the old known-only result must be dropped")
	}
	if n, _ := rdb.Exists(ctx, knownShownKey(id)).Result(); n != 0 {
		t.Fatal("the set of files must be cleared after the recheck")
	}
	rdb.SRem(ctx, moderationPending, file)

	// a woman who looks like a man on the list: the files that show him are checked again
	rememberKnownShown(ctx, file, []string{id})
	file2 := strings.Repeat("4", 40)
	knownFile(t, file2, vec(2)) // the same print: she looks exactly like "him"
	w = callKnown(t, addKnownPerson, "POST", "/", map[string]any{"fileId": file2, "key": "0:1,2,3,4", "label": "woman", "name": "y"}, nil)
	if w.Code != 200 {
		t.Fatalf("add woman: %d %s", w.Code, w.Body)
	}
	people, _ := knownLoadAll(ctx)
	if got := menLike(people, [][]float32{vec(2)}); len(got) != 1 || got[0] != id {
		t.Fatalf("menLike = %v", got)
	}
	rdb.Del(ctx, knownShownKey(id))
	rdb.SRem(ctx, moderationPending, file, file2)
}

// "Not on the list yet": only files checked with the list, with unnamed faces, not dismissed; never counted as waiting.
func TestKnownUnnamed(t *testing.T) {
	old := knownPeopleOn
	t.Cleanup(func() { knownPeopleOn = old })
	knownPeopleOn = true
	m := map[string]any{"type": "image", "autoKnownOnly": true, "autoUnnamed": 2}
	if !hasUnnamed(m) {
		t.Fatal("a file with unnamed faces must be listed")
	}
	if waitingKind(m) != "" {
		t.Fatal("a file with only unnamed faces must not wait (it is not counted in the bar)")
	}
	m["autoUnnamed"] = 0.0
	if hasUnnamed(m) {
		t.Fatal("no unnamed faces: not listed")
	}
	m["autoUnnamed"] = 1
	m["unnamedDismissedAt"] = "2026-12-02T10:00:00Z"
	if hasUnnamed(m) {
		t.Fatal("a dismissed file must not be listed")
	}
	knownPeopleOn = false
	delete(m, "unnamedDismissedAt")
	if hasUnnamed(m) {
		t.Fatal("with the flag off nothing is listed")
	}
}
