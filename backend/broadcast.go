package main

// General messages from the owner to every user ("הודעות מהערוץ"). A message is stored once; every user sees all of them.
// Each user only has a counter of the last general message he has opened (hash "notif:<email>", field bcSeen).
// So a user who logged in at any time sees all of them, and the counter shows how many are new to him.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	broadcastTitleMax = 100
	broadcastTextMax  = 2000
	broadcastsShown   = 100 // the newest ones
)

type broadcast struct {
	ID    int64           `json:"id"`
	Title string          `json:"title"`
	Text  string          `json:"text"`
	At    string          `json:"at"`
	Files []broadcastFile `json:"files"`
}

// broadcastFile: an uploaded file attached to a general message. Its name and kind come from the file's own metadata
// (never from the request). Readers open it through /api/files, which applies the same moderation as everywhere else.
type broadcastFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"` // "image", "video" or "file"
}

const broadcastFilesMax = 4

var broadcastFileID = regexp.MustCompile(`^[0-9a-f]{40}$`)

// broadcastFilesFrom: checks the attached ids and reads each file's name and kind from its metadata.
func broadcastFilesFrom(ids []string) ([]broadcastFile, error) {
	if len(ids) > broadcastFilesMax {
		return nil, errors.New("too many files")
	}
	out := []broadcastFile{}
	seen := map[string]bool{}
	for _, id := range ids {
		if !broadcastFileID.MatchString(id) || seen[id] {
			return nil, errors.New("invalid file")
		}
		seen[id] = true
		meta, err := readMetadata(id)
		if err != nil {
			return nil, errors.New("file not found")
		}
		kind := metaString(meta, "type")
		if kind != "image" && kind != "video" {
			kind = "file"
		}
		name := metaString(meta, "filename")
		if name == "" {
			name = "קובץ"
		}
		if len([]rune(name)) > 150 {
			name = string([]rune(name)[:150])
		}
		out = append(out, broadcastFile{ID: id, Name: name, Kind: kind})
	}
	return out, nil
}

// notifKey: the per-user counters (the email is lower-cased, like the presence records).
func notifKey(s Session) string { return "notif:" + presenceKey(s.Email) }

// unreadBroadcasts: general messages with a number above the one this user last opened.
func unreadBroadcasts(ctx context.Context, s Session) int {
	seen, _ := rdb.HGet(ctx, notifKey(s), "bcSeen").Int64()
	n, err := rdb.ZCount(ctx, "broadcasts:list", strconv.FormatInt(seen+1, 10), "+inf").Result()
	if err != nil {
		return 0
	}
	return int(n)
}

// createBroadcast (owner only): {"title":"...","text":"..."}
func createBroadcast(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var req struct {
		Title string   `json:"title"`
		Text  string   `json:"text"`
		Files []string `json:"files"` // ids of files uploaded through /api/admin/upload
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	files, err := broadcastFilesFrom(req.Files)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	title, ok := cleanText(req.Title, broadcastTitleMax)
	if !ok {
		http.Error(w, "title must be 1-"+strconv.Itoa(broadcastTitleMax)+" characters", http.StatusBadRequest)
		return
	}
	text, ok := cleanText(req.Text, broadcastTextMax)
	if !ok {
		http.Error(w, "text must be 1-"+strconv.Itoa(broadcastTextMax)+" characters", http.StatusBadRequest)
		return
	}
	by := ""
	if s, ok := myUser(r); ok {
		by = s.Email
	}
	id, err := rdb.Incr(ctx, "broadcast:next_id").Result()
	if err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	key := "broadcast:" + strconv.FormatInt(id, 10)
	at := nowText()
	rawFiles, _ := json.Marshal(files)
	if err := rdb.HSet(ctx, key, "id", id, "title", title, "text", text, "at", at, "by", by, "files", string(rawFiles)).Err(); err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	rdb.ZAdd(ctx, "broadcasts:list", redis.Z{Score: float64(id), Member: key})
	writeJSON(w, Response{Success: true})
}

// getMyBroadcasts: the newest general messages (no name of who wrote them is sent).
func getMyBroadcasts(w http.ResponseWriter, r *http.Request) {
	if _, ok := myUser(r); !ok {
		http.Error(w, "login required", http.StatusUnauthorized)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	ids, err := rdb.ZRevRange(ctx, "broadcasts:list", 0, broadcastsShown-1).Result()
	if err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	out := make([]broadcast, 0, len(ids))
	for _, k := range ids {
		h, err := rdb.HGetAll(ctx, k).Result()
		if err != nil || len(h) == 0 {
			continue
		}
		id, _ := strconv.ParseInt(h["id"], 10, 64)
		files := []broadcastFile{}
		if h["files"] != "" {
			_ = json.Unmarshal([]byte(h["files"]), &files)
		}
		out = append(out, broadcast{ID: id, Title: h["title"], Text: h["text"], At: h["at"], Files: files})
	}
	writeJSON(w, out)
}

// markBroadcastsSeen: {"upTo": 7} - the user has seen every general message up to this number.
func markBroadcastsSeen(w http.ResponseWriter, r *http.Request) {
	s, ok := myUser(r)
	if !ok {
		http.Error(w, "login required", http.StatusUnauthorized)
		return
	}
	var req struct {
		UpTo int64 `json:"upTo"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.UpTo < 0 {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	cur, _ := rdb.HGet(ctx, notifKey(s), "bcSeen").Int64()
	if req.UpTo > cur {
		rdb.HSet(ctx, notifKey(s), "bcSeen", req.UpTo)
	}
	writeJSON(w, Response{Success: true})
}
