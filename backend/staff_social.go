package main

// Staff chat: quoting a message and tagging (@) people.
// staff:message:<id> keeps "replyTo" (the quoted id) and "mentions" (the tagged emails, comma separated);
// staff:mentions:<email> is a sorted set of the message ids that tag that person (the chat shows "you were tagged").

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

type staffQuote struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Text string `json:"text"` // the start of the quoted message
}

type staffPerson struct {
	Email string `json:"email"`
	Name  string `json:"name"`
	Me    bool   `json:"me,omitempty"`
}

// staffPeople: everybody who has a staff role, with the public name (for the @ list).
func staffPeople() []staffPerson {
	out := []staffPerson{}
	privilegesUsers.Range(func(k, v any) bool {
		u := v.(User)
		p := u.Privileges
		if p[Admin] || p[Moderator] || p[Reviewer] || p[Writer] {
			out = append(out, staffPerson{Email: strings.ToLower(u.Email), Name: staffName(u.Email)})
		}
		return true
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// GET /api/staff/people: the names for the @ list.
func getStaffPeople(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	people := staffPeople()
	me := strings.ToLower(sessionEmail(r))
	for i := range people {
		people[i].Me = people[i].Email == me
	}
	writeJSON(w, people)
}

// cleanMentions: only real staff, each once, at most 10, never oneself.
func cleanMentions(list []string, me string) []string {
	staff := map[string]bool{}
	for _, p := range staffPeople() {
		staff[p.Email] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, e := range list {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" || e == strings.ToLower(me) || !staff[e] || seen[e] || len(out) >= 10 {
			continue
		}
		seen[e] = true
		out = append(out, e)
	}
	return out
}

// staffQuoteOf: the quoted message, short (nil when it is gone).
func staffQuoteOf(ctx context.Context, id string) *staffQuote {
	h, err := rdb.HGetAll(ctx, "staff:message:"+id).Result()
	if err != nil || len(h) == 0 {
		return nil
	}
	n, _ := strconv.ParseInt(id, 10, 64)
	text := h["text"]
	if text == "" && h["files"] != "" && h["files"] != "[]" {
		text = "📎 קובץ"
	}
	if utf8.RuneCountInString(text) > 120 {
		text = string([]rune(text)[:120]) + "…"
	}
	return &staffQuote{ID: n, Name: staffName(h["by"]), Text: text}
}

// staffMentionLast: the newest message that tags this person (0: none).
func staffMentionLast(ctx context.Context, email string) int64 {
	ids, _ := rdb.ZRevRange(ctx, "staff:mentions:"+strings.ToLower(email), 0, 0).Result()
	if len(ids) == 0 {
		return 0
	}
	n, _ := strconv.ParseInt(ids[0], 10, 64)
	return n
}
