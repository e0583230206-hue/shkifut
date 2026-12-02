package main

// KNOWN_PEOPLE (off by default): the list of known people, the owner's decision of 2.12.2026.
//
// A moderator who may approve (canReviewFigures) puts a recurring person on the list once, from a figure of the review grid: as a
// "man" (shown wherever he is recognised) or a "woman" (always blurred). The list holds only face PRINTS (128 numbers from the
// moderation service, SFace), a name and the label - no pictures. Every automatic check gets the list (field "known"); the service
// recognises figures by identity and, with its own KNOWN_PEOPLE flag on, shows ONLY named men. Such a result says "known_only":
// nobody unnamed can be visible in it, so with this flag on here:
//   - an image is not kept fully blurred "until reviewed" (STRICT_UNTIL_REVIEWED), and a crowd video is not hidden;
//   - a video does not wait for approval (HOLD_VIDEOS_UNTIL_APPROVED), and a message held for it is released.
// A moderator can still open the file, correct figures, or put more people on the list. See "KNOWN_PEOPLE" in moderation/README.md.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi"
)

var knownPeopleOn = os.Getenv("KNOWN_PEOPLE") == "1"

// knownActor: who made a change to the list (for the log and the list itself). A variable so the tests can set it without sessions.
var knownActor = sessionEmail

const (
	knownPeopleKey    = "known_people" // hash: person id -> JSON knownPerson
	knownMaxPeople    = 2000
	knownMaxPrints    = 12 // prints kept per person (from several pictures of him/her)
	knownPrintDims    = 128
	knownMaxNameRunes = 80
)

type knownPerson struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Label   string      `json:"label"` // "man" | "woman"
	Prints  [][]float32 `json:"prints"`
	AddedBy string      `json:"addedBy"`
	AddedAt string      `json:"addedAt"`
	// where the prints came from (file id + figure key), so a moderator can see why someone is on the list
	Sources []knownSource `json:"sources"`
}

type knownSource struct {
	File  string `json:"file"`
	Key   string `json:"key"`
	By    string `json:"by"`
	At    string `json:"at"`
	Label string `json:"label"`
}

func knownLoadAll(ctx context.Context) ([]knownPerson, error) {
	raw, err := rdb.HGetAll(ctx, knownPeopleKey).Result()
	if err != nil {
		return nil, err
	}
	out := make([]knownPerson, 0, len(raw))
	for _, v := range raw {
		var p knownPerson
		if json.Unmarshal([]byte(v), &p) == nil && p.ID != "" && (p.Label == "man" || p.Label == "woman") {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func knownSave(ctx context.Context, p knownPerson) error {
	data, _ := json.Marshal(p)
	return rdb.HSet(ctx, knownPeopleKey, p.ID, data).Err()
}

// knownForRequest: the list as the moderation service wants it. Nil when the flag is off. An error reading the list sends an empty
// list, which is safe: with its flag on the service then shows nobody (only moderators' corrections).
func knownForRequest(ctx context.Context) []map[string]any {
	if !knownPeopleOn {
		return nil
	}
	people, err := knownLoadAll(ctx)
	if err != nil {
		log.Printf("known people: cannot read the list (%v); the check gets an empty list", err)
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(people))
	for _, p := range people {
		if len(p.Prints) == 0 {
			continue
		}
		out = append(out, map[string]any{"id": p.ID, "name": p.Name, "label": p.Label, "emb": p.Prints})
	}
	return out
}

// knownOnlyResult: the last automatic check ran with the list and could show nobody unnamed (see the top of this file).
func knownOnlyResult(meta map[string]any) bool {
	v, _ := meta["autoKnownOnly"].(bool)
	return knownPeopleOn && v
}

// knownUnnamedMax: at most this many "not on the list yet" files are listed (the newest).
const knownUnnamedMax = 200

// hasUnnamed: a file checked with the list that shows people with a clear face who are not on it, and that no moderator has dismissed.
func hasUnnamed(meta map[string]any) bool {
	if !knownOnlyResult(meta) || metaString(meta, "unnamedDismissedAt") != "" {
		return false
	}
	switch n := meta["autoUnnamed"].(type) {
	case int:
		return n > 0
	case float64:
		return n > 0
	}
	return false
}

// POST /api/admin/files/{fileid}/unnamed-dismiss (approvers): "nobody here needs a name" - the file leaves the "not on the list" section.
func dismissUnnamed(w http.ResponseWriter, r *http.Request) {
	id := stripExtension(chi.URLParam(r, "fileid"))
	if !validFileId(id) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	metaMu.Lock()
	meta, err := readMetadata(id)
	if err != nil {
		metaMu.Unlock()
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}
	meta["unnamedDismissedAt"] = time.Now().UTC().Format(time.RFC3339)
	meta["unnamedDismissedBy"] = knownActor(r)
	err = writeMetadata(id, meta)
	metaMu.Unlock()
	if err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	waitingInvalidate()
	writeJSON(w, map[string]any{"ok": true})
}

// figurePrints: the prints of one figure of a file's review grid (written by the moderation service).
func figurePrints(fileID, key string) ([][]float32, error) {
	meta, err := readMetadata(fileID)
	if err != nil || !isModeratedType(metaString(meta, "type")) {
		return nil, errors.New("file not found")
	}
	hash, ok := metaHash(meta)
	if !ok {
		return nil, errors.New("file not found")
	}
	m, err := readReviewManifest(hash)
	if err != nil {
		return nil, errors.New("the file has no review grid yet")
	}
	for _, f := range m.Figures {
		if k, _ := f["key"].(string); k != key {
			continue
		}
		raw, _ := f["emb"].([]any)
		var prints [][]float32
		for _, e := range raw {
			if v := toPrint(e); v != nil {
				prints = append(prints, v)
			}
		}
		if len(prints) == 0 {
			return nil, errors.New("no clear face for this figure")
		}
		return prints, nil
	}
	return nil, errors.New("figure not found")
}

// toPrint: a JSON array of 128 finite numbers with a usable length, else nil.
func toPrint(e any) []float32 {
	arr, ok := e.([]any)
	if !ok || len(arr) != knownPrintDims {
		return nil
	}
	v := make([]float32, knownPrintDims)
	var n float64
	for i, x := range arr {
		f, ok := x.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil
		}
		v[i] = float32(f)
		n += f * f
	}
	if n < 1e-6 {
		return nil
	}
	return v
}

func newKnownID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func cleanKnownName(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > knownMaxNameRunes {
		s = string([]rune(s)[:knownMaxNameRunes])
	}
	return s
}

// publicKnown: a person without the prints (for the pages).
func publicKnown(p knownPerson) map[string]any {
	return map[string]any{"id": p.ID, "name": p.Name, "label": p.Label, "prints": len(p.Prints),
		"addedBy": p.AddedBy, "addedAt": p.AddedAt, "sources": p.Sources}
}

// GET /api/admin/known-people (approvers): the list, without prints.
func getKnownPeople(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	people, err := knownLoadAll(ctx)
	if err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	out := make([]map[string]any, 0, len(people))
	for _, p := range people {
		out = append(out, publicKnown(p))
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, map[string]any{"enabled": knownPeopleOn, "people": out})
}

// POST /api/admin/known-people (approvers) {fileId, key, label, name} -> a new person, or {fileId, key, personId} -> more prints
// of someone already on the list (a new picture of him helps to recognise him again). The label of an existing person is not
// changed this way: a figure added "to X" must agree with X's label.
func addKnownPerson(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FileID   string `json:"fileId"`
		Key      string `json:"key"`
		Label    string `json:"label"`
		Name     string `json:"name"`
		PersonID string `json:"personId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	fileID := stripExtension(body.FileID)
	if !validFileId(fileID) || body.Key == "" || len(body.Key) > 100 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	prints, err := figurePrints(fileID, body.Key)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	by := knownActor(r)
	now := time.Now().UTC().Format(time.RFC3339)

	var p knownPerson
	if body.PersonID != "" {
		raw, err := rdb.HGet(ctx, knownPeopleKey, body.PersonID).Result()
		if err != nil || json.Unmarshal([]byte(raw), &p) != nil {
			http.Error(w, "person not found", http.StatusNotFound)
			return
		}
		if body.Label != "" && body.Label != p.Label {
			http.Error(w, "label mismatch", http.StatusConflict)
			return
		}
	} else {
		name := cleanKnownName(body.Name)
		if name == "" || (body.Label != "man" && body.Label != "woman") {
			http.Error(w, "name and label (man|woman) required", http.StatusBadRequest)
			return
		}
		if n, _ := rdb.HLen(ctx, knownPeopleKey).Result(); n >= knownMaxPeople {
			http.Error(w, "the list is full", http.StatusConflict)
			return
		}
		p = knownPerson{ID: newKnownID(), Name: name, Label: body.Label, AddedBy: by, AddedAt: now}
	}
	for _, s := range p.Sources {
		if s.File == fileID && s.Key == body.Key {
			writeJSON(w, publicKnown(p)) // this figure is already there
			return
		}
	}
	p.Prints = append(p.Prints, prints...)
	if len(p.Prints) > knownMaxPrints {
		p.Prints = p.Prints[len(p.Prints)-knownMaxPrints:] // the newest pictures are kept
	}
	p.Sources = append(p.Sources, knownSource{File: fileID, Key: body.Key, By: by, At: now, Label: p.Label})
	if len(p.Sources) > 50 {
		p.Sources = p.Sources[len(p.Sources)-50:]
	}
	if err := knownSave(ctx, p); err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	log.Printf("known people: %s added %s (%s) from file %s, %d prints in total", by, p.ID, p.Label, fileID, len(p.Prints))
	if p.Label == "woman" {
		// she may have been taken for a man on the list in files already published: check those files again
		if people, err := knownLoadAll(ctx); err == nil {
			if ids := menLike(people, prints); len(ids) > 0 {
				go recheckKnownShown(ids)
			}
		}
	}
	writeJSON(w, publicKnown(p))
}

// PATCH /api/admin/known-people/{id} (approvers) {name?, label?}
func updateKnownPerson(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name  *string `json:"name"`
		Label *string `json:"label"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	id := chi.URLParam(r, "id")
	raw, err := rdb.HGet(ctx, knownPeopleKey, id).Result()
	var p knownPerson
	if err != nil || json.Unmarshal([]byte(raw), &p) != nil {
		http.Error(w, "person not found", http.StatusNotFound)
		return
	}
	if body.Name != nil {
		if n := cleanKnownName(*body.Name); n != "" {
			p.Name = n
		}
	}
	was := p.Label
	if body.Label != nil {
		if *body.Label != "man" && *body.Label != "woman" {
			http.Error(w, "label must be man or woman", http.StatusBadRequest)
			return
		}
		p.Label = *body.Label
	}
	if err := knownSave(ctx, p); err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	if was == "man" && p.Label == "woman" {
		go recheckKnownShown([]string{p.ID}) // files that show "him" are blurred at once and checked again
	}
	log.Printf("known people: %s changed %s (now %s)", knownActor(r), p.ID, p.Label)
	writeJSON(w, publicKnown(p))
}

// DELETE /api/admin/known-people/{id} (approvers)
func deleteKnownPerson(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	id := chi.URLParam(r, "id")
	raw, _ := rdb.HGet(ctx, knownPeopleKey, id).Result()
	n, err := rdb.HDel(ctx, knownPeopleKey, id).Result()
	if err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	if n == 0 {
		http.Error(w, "person not found", http.StatusNotFound)
		return
	}
	log.Printf("known people: %s removed %s", knownActor(r), id)
	var p knownPerson
	if json.Unmarshal([]byte(raw), &p) == nil && p.Label == "man" {
		go recheckKnownShown([]string{id}) // nobody may be shown as him any more
	}
	writeJSON(w, map[string]any{"ok": true})
}

// ---------- files that show someone from the list ----------

func knownShownKey(personID string) string { return "known_shown:" + personID }

// knownWomanMin: the service's KNOWN_WOMAN_MIN (cosine at which a print counts as a woman on the list). Used here only to choose
// which files to check again when a woman is added; the service applies its own value.
var knownWomanMin = func() float64 {
	if v, err := parseFloatEnv("KNOWN_WOMAN_MIN"); err == nil {
		return v
	}
	return 0.363
}()

// rememberKnownShown: this file shows these people from the list (from the check's result). A superset is fine: at worst a file is
// checked once more than needed.
func rememberKnownShown(ctx context.Context, fileID string, ids []string) {
	for _, pid := range ids {
		if pid != "" {
			rdb.SAdd(ctx, knownShownKey(pid), fileID)
		}
	}
}

// recheckKnownShown: someone shown in these files must not be shown any more (removed from the list, relabelled as a woman, or a
// woman was added who looks like him). Each file is blurred at once for readers (pending) and checked again with the current list.
// A whole-file decision a moderator made by hand stays (it does not depend on the list).
func recheckKnownShown(personIDs []string) int {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	files := map[string]bool{}
	for _, pid := range personIDs {
		ids, _ := rdb.SMembers(ctx, knownShownKey(pid)).Result()
		for _, id := range ids {
			files[id] = true
		}
		rdb.Del(ctx, knownShownKey(pid))
	}
	n := 0
	for id := range files {
		if !validFileId(id) {
			continue
		}
		metaMu.Lock()
		meta, err := readMetadata(id)
		if err != nil {
			metaMu.Unlock()
			continue
		}
		if metaString(meta, "reviewedBy") == "" {
			meta["moderation"] = ModPending
		}
		meta["modGen"] = metaGeneration(meta) + 1
		delete(meta, "autoKnownOnly")
		clearApproval(meta)
		err = writeMetadata(id, meta)
		status := metaString(meta, "moderation")
		metaMu.Unlock()
		if err != nil {
			continue
		}
		modTracker.Reset(id)
		enqueueModerationUrgent(id)
		publishFileModeration(ctx, id, status)
		n++
	}
	if n > 0 {
		log.Printf("known people: %d files checked again after a change to the list", n)
	}
	return n
}

// menLike: the men on the list with a print at knownWomanMin or more to any of these (a new woman's) prints.
func menLike(people []knownPerson, prints [][]float32) []string {
	var out []string
	for _, p := range people {
		if p.Label != "man" {
			continue
		}
		if maxCosine(p.Prints, prints) >= knownWomanMin {
			out = append(out, p.ID)
		}
	}
	return out
}

func maxCosine(a, b [][]float32) float64 {
	best := -1.0
	for _, x := range a {
		nx := norm(x)
		for _, y := range b {
			ny := norm(y)
			if nx == 0 || ny == 0 || len(x) != len(y) {
				continue
			}
			var d float64
			for i := range x {
				d += float64(x[i]) * float64(y[i])
			}
			if c := d / (nx * ny); c > best {
				best = c
			}
		}
	}
	return best
}

func parseFloatEnv(name string) (float64, error) {
	v := os.Getenv(name)
	if v == "" {
		return 0, errors.New("not set")
	}
	return strconv.ParseFloat(v, 64)
}

func norm(v []float32) float64 {
	var s float64
	for _, x := range v {
		s += float64(x) * float64(x)
	}
	return math.Sqrt(s)
}
