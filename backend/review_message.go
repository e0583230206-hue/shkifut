package main

// The review page (/review-queue) shows the whole message of a waiting file (its text and all its files, so the reviewer understands
// what the video is), and lets everyone who may open that page delete the message from there (the owner's decision, 2.12.2026).
// The channel itself is unchanged: there only a Writer deletes.
//
// The delete is bound to the file under review: the message must still reference that file. So the review page cannot be used to
// delete any message at all, only the message of a picture or video that went through the review.

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi"
	"github.com/redis/go-redis/v9"
)

var reviewFileIDRe = regexp.MustCompile(`^[0-9a-f]{40}$`)

// fallbackScanLimit: before the file index is built, only the newest messages are read (a waiting file is a new one).
const fallbackScanLimit = 20000

// liveMessageOfFile: the id and the stored fields of the newest message that is not deleted and whose text references the file now.
// ok is false when there is none (the message was deleted, or not sent yet).
func liveMessageOfFile(ctx context.Context, fileID string) (id int, h map[string]string, ok bool) {
	var keys []string
	indexed := fileIndexReady(ctx)
	if indexed {
		keys, _ = rdb.SMembers(ctx, fileMsgsKey(fileID)).Result()
	} else {
		keys, _ = rdb.ZRevRange(ctx, "m_times:1", 0, fallbackScanLimit-1).Result()
	}
	if !indexed {
		keys = keysWithText(ctx, keys, "/api/files/"+fileID) // the index is off: read only the texts, in batches, and keep the ones with the file
	}
	best := -1
	var bestH map[string]string
	for _, k := range keys {
		n, err := strconv.Atoi(strings.TrimPrefix(k, "messages:"))
		if err != nil || n <= best {
			continue
		}
		fields, err := rdb.HGetAll(ctx, k).Result()
		if err != nil || len(fields) == 0 || fields["deleted"] == "1" || fields["deleted"] == "true" {
			continue
		}
		if !containsRef(fields["text"], fileID) {
			continue // a stale index entry: the message was edited and no longer has the file
		}
		best, bestH = n, fields
	}
	if best < 0 {
		return 0, nil, false
	}
	return best, bestH, true
}

// keysWithText: the message keys whose text contains needle (one round trip per 500 messages).
func keysWithText(ctx context.Context, keys []string, needle string) []string {
	var out []string
	for start := 0; start < len(keys); start += 500 {
		end := min(start+500, len(keys))
		pipe := rdb.Pipeline()
		cmds := make([]*redis.StringCmd, 0, end-start)
		for _, k := range keys[start:end] {
			cmds = append(cmds, pipe.HGet(ctx, k, "text"))
		}
		_, _ = pipe.Exec(ctx) // a missing text is redis.Nil: that message is simply skipped
		for i, c := range cmds {
			if t, err := c.Result(); err == nil && strings.Contains(t, needle) {
				out = append(out, keys[start+i])
			}
		}
	}
	return out
}

func containsRef(text, fileID string) bool {
	for _, f := range refsInText(text) {
		if f == fileID {
			return true
		}
	}
	return false
}

// GET /api/admin/review/file-message/{fileid}: the message of a waiting file, or 404 when it has none.
func getReviewFileMessage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	fileID := chi.URLParam(r, "fileid")
	if !reviewFileIDRe.MatchString(fileID) {
		http.NotFound(w, r)
		return
	}
	id, h, ok := liveMessageOfFile(ctx, fileID)
	if !ok {
		http.NotFound(w, r)
		return
	}
	m := messageForPage(ctx, r, id, h)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(m)
}

// POST /api/admin/review/delete-message {fileId, messageId}: deletes the message of a file under review.
func deleteReviewMessage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var body struct {
		FileID    string `json:"fileId"`
		MessageID int    `json:"messageId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || !reviewFileIDRe.MatchString(body.FileID) || body.MessageID <= 0 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	key := fmt.Sprintf("messages:%d", body.MessageID)
	fields, err := rdb.HGetAll(ctx, key).Result()
	if err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	if len(fields) == 0 || fields["deleted"] == "1" || fields["deleted"] == "true" {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if !containsRef(fields["text"], body.FileID) {
		http.Error(w, "the message does not hold this file", http.StatusForbidden)
		return
	}
	id := strconv.Itoa(body.MessageID)
	if err := funcDeleteMessage(ctx, id); err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	afterMessageDeleted(ctx, id, &Message{ID: body.MessageID, Deleted: true})
	log.Printf("review: message %d deleted from the review page by %s (file %s)", body.MessageID, sessionEmail(r), body.FileID)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(Response{Success: true})
}
