package main

// "Who is blurring this file right now": a mark, not a lock (the owner's choice, 19.11.2026).
// The manual blur window says "I am here" every few seconds while it is open and "I left" when it closes;
// every moderator sees the mark on the file. Nobody is blocked: a second person can still open the tool, sees a warning,
// and if someone else saved in the meantime, the save asks first (see manualConflict).
//
// Redis: manualedit:<fileId> is a hash email -> {"name","since","seen"}, the key expires shortly after the last sign of life;
// manualedit:files is the set of the files that may have someone in them (cleaned on every read).

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"time"

	"github.com/go-chi/chi"
)

const (
	manualEditingAlive = 30 * time.Second // no sign of life for this long (a closed laptop, a lost connection): the mark goes away
	manualEditingKeep  = 40 * time.Second // the key's own expiry, a little longer
	manualEditingFiles = "manualedit:files"
)

func manualEditingKey(id string) string { return "manualedit:" + id }

type manualEditor struct {
	Name  string `json:"name"`
	Since string `json:"since"`
	Seen  int64  `json:"seen,omitempty"`
	Me    bool   `json:"me,omitempty"`
	email string
}

// manualEditorsOf: who is in the file now (old entries are dropped on the way), the earliest first.
func manualEditorsOf(ctx context.Context, id string, now time.Time) []manualEditor {
	all, err := rdb.HGetAll(ctx, manualEditingKey(id)).Result()
	if err != nil {
		return nil
	}
	var out []manualEditor
	for email, raw := range all {
		var e manualEditor
		if json.Unmarshal([]byte(raw), &e) != nil || now.Sub(time.Unix(e.Seen, 0)) > manualEditingAlive {
			rdb.HDel(ctx, manualEditingKey(id), email)
			continue
		}
		e.email = email
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Since < out[j].Since })
	return out
}

func publishManualEditing(ctx context.Context) {
	// no names in the event: the moderators ask for the list (only approvers get the event at all)
	rdb.Publish(ctx, "events", []byte(`{"type":"manual-editing","approversOnly":true}`))
}

// POST /api/admin/files/{fileid}/manual-blur/editing: "I am in the tool" (on opening, then every few seconds).
// The answer is the other people who are in it too.
func manualEditingHere(w http.ResponseWriter, r *http.Request) {
	id := stripExtension(chi.URLParam(r, "fileid"))
	if !validFileId(id) {
		http.NotFound(w, r)
		return
	}
	email := sessionEmail(r)
	ctx := r.Context()
	now := time.Now()
	key := manualEditingKey(id)
	since := now.UTC().Format(time.RFC3339)
	isNew := true
	if raw, err := rdb.HGet(ctx, key, email).Result(); err == nil {
		var old manualEditor
		if json.Unmarshal([]byte(raw), &old) == nil && now.Sub(time.Unix(old.Seen, 0)) <= manualEditingAlive {
			since, isNew = old.Since, false
		}
	}
	b, _ := json.Marshal(manualEditor{Name: staffName(email), Since: since, Seen: now.Unix()})
	rdb.HSet(ctx, key, email, string(b))
	rdb.Expire(ctx, key, manualEditingKeep)
	rdb.SAdd(ctx, manualEditingFiles, id)
	if isNew {
		publishManualEditing(ctx)
	}
	others := []manualEditor{}
	for _, e := range manualEditorsOf(ctx, id, now) {
		if e.email != email {
			e.Seen = 0
			others = append(others, e)
		}
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, map[string]any{"others": others})
}

// DELETE /api/admin/files/{fileid}/manual-blur/editing: "I left" (saved, closed the window, or closed the tab).
func manualEditingLeft(w http.ResponseWriter, r *http.Request) {
	id := stripExtension(chi.URLParam(r, "fileid"))
	if !validFileId(id) {
		http.NotFound(w, r)
		return
	}
	if n, _ := rdb.HDel(r.Context(), manualEditingKey(id), sessionEmail(r)).Result(); n > 0 {
		publishManualEditing(r.Context())
	}
	writeJSON(w, map[string]any{"success": true})
}

// GET /api/admin/manual-editing: every file someone is blurring now -> who (for the mark on the media and in the review queue).
func getManualEditing(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := time.Now()
	me := sessionEmail(r)
	out := map[string][]manualEditor{}
	ids, _ := rdb.SMembers(ctx, manualEditingFiles).Result()
	for _, id := range ids {
		eds := manualEditorsOf(ctx, id, now)
		if len(eds) == 0 {
			rdb.SRem(ctx, manualEditingFiles, id)
			continue
		}
		for i := range eds {
			eds[i].Me, eds[i].Seen = eds[i].email == me, 0
		}
		out[id] = eds
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, out)
}

// manualConflict: the person opened the tool when the saved manual blur was baseAt ("" = none). If someone else has saved
// since (or a video render of someone else is running), the save stops and asks, unless force. nil baseAt: an old client, no check.
func manualConflict(meta map[string]any, id, user string, baseAt *string, force bool) (by, at string, conflict bool) {
	if baseAt == nil || force {
		return "", "", false
	}
	cur, curBy := "", ""
	if e := manualEntry(meta); e != nil {
		cur, curBy = metaString(e, "at"), metaString(e, "by")
	}
	if cur != *baseAt && curBy != user {
		return staffName(curBy), cur, true
	}
	if metaString(meta, "type") == "video" {
		manualJobsMu.Lock()
		j := manualJobs[id]
		running := j != nil && (j.State == "queued" || j.State == "rendering") && j.By != "" && j.By != user
		jobBy, jobAt := "", ""
		if running {
			jobBy, jobAt = j.By, j.Started.UTC().Format(time.RFC3339)
		}
		manualJobsMu.Unlock()
		if running {
			return staffName(jobBy), jobAt, true
		}
	}
	return "", "", false
}

func writeManualConflict(w http.ResponseWriter, by, at string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusConflict)
	json.NewEncoder(w).Encode(map[string]any{"conflict": true, "by": by, "at": at})
}

// manualSavedBy: the public name and the time of the saved manual blur, for the bar under the media.
func manualSavedBy(meta map[string]any) (string, string) {
	if e := manualEntry(meta); e != nil {
		if by := metaString(e, "by"); by != "" {
			return staffName(by), metaString(e, "at")
		}
	}
	return "", ""
}
