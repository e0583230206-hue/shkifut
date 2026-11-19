package main

// Likes in the staff chat: one 👍 per person per message, pressed again to take it back.
// Redis: staff:likes:<messageId> is the set of the emails that liked it; staff:likes:rev goes up on every change,
// so the chat (which only asks for NEW messages every few seconds) knows when to ask for the likes again.

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/go-chi/chi"
)

const staffLikesRev = "staff:likes:rev"

func staffLikesKey(id string) string { return "staff:likes:" + id }

type staffLikes struct {
	Count int      `json:"count"`
	Mine  bool     `json:"mine"`
	Names []string `json:"names"` // public names, for "who liked"
}

func staffLikesOf(ctx context.Context, id, me string) staffLikes {
	emails, _ := rdb.SMembers(ctx, staffLikesKey(id)).Result()
	out := staffLikes{Count: len(emails), Names: []string{}}
	for _, e := range emails {
		if e == me {
			out.Mine = true
		}
		out.Names = append(out.Names, staffName(e))
	}
	sort.Strings(out.Names)
	return out
}

// POST /api/staff/messages/{id}/like: like, or take the like back.
func toggleStaffLike(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	if n, _ := rdb.Exists(ctx, "staff:message:"+id).Result(); n == 0 {
		http.NotFound(w, r)
		return
	}
	me := sessionEmail(r)
	if me == "" {
		http.Error(w, "login required", http.StatusUnauthorized)
		return
	}
	// not on one's own message
	if owner, _ := rdb.HGet(ctx, "staff:message:"+id, "owner").Result(); owner == staffIdentity(r) {
		http.Error(w, "not on your own message", http.StatusBadRequest)
		return
	}
	key := staffLikesKey(id)
	if added, _ := rdb.SAdd(ctx, key, me).Result(); added == 0 {
		rdb.SRem(ctx, key, me) // it was there: take it back
	}
	rdb.Incr(ctx, staffLikesRev)
	writeJSON(w, staffLikesOf(ctx, id, me))
}

// GET /api/staff/likes?ids=1,2,3: the likes of the messages the chat shows (at most 200).
func getStaffLikes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	me := sessionEmail(r)
	out := map[string]staffLikes{}
	for i, id := range strings.Split(r.URL.Query().Get("ids"), ",") {
		if i >= 200 {
			break
		}
		if _, err := strconv.ParseInt(id, 10, 64); err != nil {
			continue
		}
		out[id] = staffLikesOf(ctx, id, me)
	}
	rev, _ := rdb.Get(ctx, staffLikesRev).Int64()
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, map[string]any{"rev": rev, "likes": out})
}
