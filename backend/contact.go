package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"channel/formlimits"
	"github.com/redis/go-redis/v9"
)

// Contact form ("צור קשר"): public submit with spam protection, inbox for moderators.

type ContactMessage struct {
	ID          int64     `json:"id" redis:"id"`
	Name        string    `json:"name" redis:"name"`
	Email       string    `json:"email" redis:"email"`
	Phone       string    `json:"phone" redis:"phone"`
	Subject     string    `json:"subject" redis:"subject"`
	Message     string    `json:"message" redis:"message"`
	CreatedAt   time.Time `json:"createdAt" redis:"createdAt"`
	Handled     bool      `json:"handled" redis:"handled"`
	UserEmail   string    `json:"userEmail,omitempty" redis:"userEmail"` // logged-in sender, if any
	HandledBy   string    `json:"handledBy,omitempty" redis:"handledBy"` // moderator who marked it handled (set only while handled)
	HandledAt   string    `json:"handledAt,omitempty" redis:"handledAt"` // RFC3339
	Reply       string    `json:"reply,omitempty" redis:"reply"`         // shown to the sender in his personal area
	RepliedAt   string    `json:"repliedAt,omitempty" redis:"repliedAt"`
	ReplyBy     string    `json:"replyBy,omitempty" redis:"replyBy"` // admin only
	SeenReplyAt string    `json:"seenReplyAt,omitempty" redis:"seenReplyAt"`
}

const (
	contactMinFillMs = 3000 // humans need a few seconds to fill the form
)

var (
	contactEmailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	contactURLRe   = regexp.MustCompile(`(?i)https?://|www\.`)
)

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr) // set from X-Real-IP by middleware.RealIP behind nginx
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func submitContact(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if _, ok := myUser(r); !ok { // login is required: the reply goes to the sender's personal area
		http.Error(w, "login required", http.StatusUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, contactBodyMax)
	// Every try counts loosely, even an invalid one (cheap junk), before anything is read.
	if ok, broken, err := formLimiter.Allow("contact:try:"+clientIP(r), contactTryRules...); err != nil {
		log.Println("contact rate limit counter:", err)
	} else if !ok {
		log.Printf("contact refused: too many tries (rule %s)", broken.Name)
		http.Error(w, "too many attempts, try again later", http.StatusTooManyRequests)
		return
	}

	var req struct {
		Name      string `json:"name"`
		Email     string `json:"email"`
		Phone     string `json:"phone"`
		Subject   string `json:"subject"`
		Message   string `json:"message"`
		Website   string `json:"website"`   // honeypot: hidden field, must stay empty
		ElapsedMs int64  `json:"elapsedMs"` // time the form was open
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	trim := strings.TrimSpace
	req.Name, req.Email, req.Phone, req.Subject, req.Message = trim(req.Name), trim(req.Email), trim(req.Phone), trim(req.Subject), trim(req.Message)

	// Bots that fill the hidden field: answer as if accepted, so they learn nothing.
	if req.Website != "" {
		writeJSON(w, Response{Success: true})
		return
	}
	// A real sender who was too quick (or a script) is told plainly that nothing was saved, never "sent".
	if req.ElapsedMs < contactMinFillMs {
		http.Error(w, "too early", http.StatusTooEarly) // 425: the client waits a moment and sends again
		return
	}
	switch {
	case utf8.RuneCountInString(req.Message) < 5 || utf8.RuneCountInString(req.Message) > contactMessageMax:
		http.Error(w, "message length", http.StatusBadRequest)
		return
	case utf8.RuneCountInString(req.Name) > 100 || utf8.RuneCountInString(req.Subject) > 200 || len(req.Phone) > 30:
		http.Error(w, "field too long", http.StatusBadRequest)
		return
	case req.Email != "" && (len(req.Email) > 200 || !contactEmailRe.MatchString(req.Email)):
		http.Error(w, "invalid email", http.StatusBadRequest)
		return
	case req.Email == "" && req.Phone == "":
		http.Error(w, "email or phone required", http.StatusBadRequest)
		return
	case len(contactURLRe.FindAllString(req.Message, -1)) > 3:
		http.Error(w, "too many links", http.StatusBadRequest)
		return
	}

	// Rate limit per address (10 minutes, hour, day) and for the whole site.
	for _, c := range []struct {
		key   string
		rules []formlimits.Rule
	}{{"contact:send:" + clientIP(r), contactSendRules}, {"contact:all", contactAllRules}} {
		allowed, broken, err := formLimiter.Allow(c.key, c.rules...)
		if err != nil {
			log.Println("contact rate limit counter:", err)
		}
		if !allowed {
			log.Printf("contact refused: too many messages (%s, rule %s)", c.key, broken.Name)
			http.Error(w, "too many messages, try again later", http.StatusTooManyRequests)
			return
		}
	}

	id, err := rdb.Incr(ctx, "contact:next_id").Result()
	if err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	msg := ContactMessage{ID: id, Name: req.Name, Email: req.Email, Phone: req.Phone, Subject: req.Subject,
		Message: req.Message, CreatedAt: time.Now()}
	s, _ := myUser(r) // the form is for logged-in users only (see submitContact), so the reply can reach his personal area
	msg.UserEmail = s.Email
	if err := checkPrivateFilesOwned(ctx, s, msg.Message); err != nil {
		http.Error(w, "file not allowed", http.StatusBadRequest)
		return
	}
	k := fmt.Sprintf("contact:%d", id)
	if err := rdb.HSet(ctx, k, msg).Err(); err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	rdb.ZAdd(ctx, "contact:list", redis.Z{Score: float64(msg.CreatedAt.Unix()), Member: k})
	rdb.ZAdd(ctx, "contact:open", redis.Z{Score: float64(msg.CreatedAt.Unix()), Member: k})
	linkPrivateFiles(ctx, msg.Message, k)
	writeJSON(w, Response{Success: true})
}

// getContactMessages lists messages newest first: ?status=open|all
func getContactMessages(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	list := "contact:list"
	if r.URL.Query().Get("status") != "all" {
		list = "contact:open"
	}
	keys, err := rdb.ZRevRange(ctx, list, 0, 499).Result()
	if err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	out := make([]ContactMessage, 0, len(keys))
	for _, k := range keys {
		var m ContactMessage
		if err := rdb.HGetAll(ctx, k).Scan(&m); err == nil && m.ID != 0 {
			if m.HandledBy != "" {
				m.HandledBy = staffName(m.HandledBy)
			}
			if m.ReplyBy != "" {
				m.ReplyBy = staffName(m.ReplyBy)
			}
			out = append(out, m)
		}
	}
	writeJSON(w, out)
}

// setContactHandled marks a message handled / open again: {"id": 1, "handled": true}
func setContactHandled(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var req struct {
		ID      int64 `json:"id"`
		Handled bool  `json:"handled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID <= 0 {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	k := fmt.Sprintf("contact:%d", req.ID)
	if n, _ := rdb.Exists(ctx, k).Result(); n == 0 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	by := ""
	if s, ok := myUser(r); ok {
		by = s.Email
	}
	rdb.HSet(ctx, k, "handled", req.Handled)
	if req.Handled {
		rdb.HSet(ctx, k, "handledBy", by, "handledAt", nowText())
		rdb.RPush(ctx, k+":log", "handled|"+by+"|"+nowText())
		rdb.ZRem(ctx, "contact:open", k)
	} else {
		rdb.RPush(ctx, k+":log", "reopened|"+by+"|"+nowText())
		created, _ := rdb.ZScore(ctx, "contact:list", k).Result()
		rdb.ZAdd(ctx, "contact:open", redis.Z{Score: created, Member: k})
	}
	writeJSON(w, Response{Success: true})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
