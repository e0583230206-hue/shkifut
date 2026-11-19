package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"channel/formlimits"
)

// reportedAuthorEmail: the e-mail of the author of a reported message, if the message has one. Empty when the author is not an address.
func reportedAuthorEmail(authorId string) string {
	if strings.Contains(authorId, "@") && !strings.ContainsAny(authorId, " \t\r\n") {
		return authorId
	}
	return ""
}

type Report struct {
	Id            int64     `json:"id" redis:"id"`
	MessageId     int64     `json:"messageId" redis:"messageId"`
	Reason        string    `json:"reason" redis:"reason"`
	CreatedAt     time.Time `json:"createdAt" redis:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt" redis:"updatedAt"`
	ReporterID    string    `json:"reporterId" redis:"reporterId"`
	ReportedEmail string    `json:"reportedEmail" redis:"reportedEmail"`
	ReporterName  string    `json:"reporterName" redis:"reporterName"`
	Closed        bool      `json:"closed" redis:"closed"`
	ClosedBy      string    `json:"closedBy,omitempty" redis:"closedBy"` // the moderator who closed it (set only while closed)
	ClosedAt      string    `json:"closedAt,omitempty" redis:"closedAt"` // RFC3339
	Reply         string    `json:"reply,omitempty" redis:"reply"`       // shown to the reporter in his personal area
	RepliedAt     string    `json:"repliedAt,omitempty" redis:"repliedAt"`
	ReplyBy       string    `json:"replyBy,omitempty" redis:"replyBy"` // admin only
	SeenReplyAt   string    `json:"seenReplyAt,omitempty" redis:"seenReplyAt"`
}

type Reports []*Report

type ReportStatus string

const (
	Open   ReportStatus = "open"
	Closed ReportStatus = "closed"
	All    ReportStatus = "all"
)

func (s ReportStatus) IsValid() bool {
	return s == Open || s == Closed || s == All
}

func reportMessage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	session, _ := store.Get(r, cookieName)
	s, ok := session.Values["user"].(Session)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Only the message number and the reason are taken from the request; everything else is filled in here.
	r.Body = http.MaxBytesReader(w, r.Body, reportBodyMax)
	defer r.Body.Close()
	var in struct {
		MessageId int64    `json:"messageId"`
		Reason    string   `json:"reason"`
		Files     []string `json:"files"` // optional private attachments (ids uploaded by this person)
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	reason, err := formlimits.Clean(in.Reason, reportReasonMin, reportReasonMax)
	if err != nil {
		http.Error(w, "reason must be "+strconv.Itoa(reportReasonMin)+"-"+strconv.Itoa(reportReasonMax)+" characters", http.StatusBadRequest)
		return
	}
	if in.MessageId <= 0 {
		http.Error(w, "Invalid message", http.StatusBadRequest)
		return
	}
	// private attachments: this person's own uploads only; they are written into the report's text as links
	fileEmbeds, err := privateFileEmbedLines(ctx, s, in.Files)
	if err != nil {
		http.Error(w, "file not allowed", http.StatusBadRequest)
		return
	}
	if fileEmbeds != "" {
		reason = reason + string(rune(10)) + fileEmbeds
	}
	if n, err := rdb.Exists(ctx, fmt.Sprintf("messages:%d", in.MessageId)).Result(); err != nil || n == 0 {
		http.Error(w, "Message not found", http.StatusNotFound)
		return
	}

	reporter := s.ID
	if reporter == "" {
		reporter = s.Email
	}
	for _, c := range []struct {
		key   string
		rules []formlimits.Rule
	}{{"report:user:" + reporter, reportUserRules}, {"report:ip:" + clientIP(r), reportIPRules}, {"report:all", reportAllRules}} {
		allowed, broken, err := formLimiter.Allow(c.key, c.rules...)
		if err != nil {
			log.Println("report rate limit counter:", err)
		}
		if !allowed {
			log.Printf("report refused: too many (%s, rule %s)", c.key, broken.Name)
			http.Error(w, "too many reports, try again later", http.StatusTooManyRequests)
			return
		}
	}
	// The same account reports the same message only once a day.
	if fresh, err := rdb.SetNX(ctx, fmt.Sprintf("report:seen:%s:%d", reporter, in.MessageId), 1, 24*time.Hour).Result(); err == nil && !fresh {
		http.Error(w, "already reported", http.StatusConflict)
		return
	}

	// The reported party is the AUTHOR of the message, not the reporter. Only an address is stored; "Anonymous" (bridge posts) stays empty.
	author, _ := rdb.HGet(ctx, fmt.Sprintf("messages:%d", in.MessageId), "authorId").Result()
	report := Report{MessageId: in.MessageId, Reason: reason, CreatedAt: time.Now(), ReporterID: s.ID, ReportedEmail: reportedAuthorEmail(author), ReporterName: s.Username}
	if err := dbReportMessage(ctx, &report); err != nil {
		log.Println("Error saving report:", err)
		http.Error(w, "Error saving report", http.StatusInternalServerError)
		return
	}
	linkPrivateFiles(ctx, reason, fmt.Sprintf("report:%d", report.Id))

	var response Response
	response.Success = true
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func getReports(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	status := ReportStatus(r.URL.Query().Get("status"))
	if !status.IsValid() {
		http.Error(w, "Invalid status", http.StatusBadRequest)
		return
	}

	reports, err := dbGetReports(ctx, status)
	if err != nil {
		log.Printf("Error retrieving reports: %v\n", err)
		http.Error(w, "Error retrieving reports", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	for _, r := range reports {
		if r.ClosedBy != "" {
			r.ClosedBy = staffName(r.ClosedBy)
		}
		if r.ReplyBy != "" {
			r.ReplyBy = staffName(r.ReplyBy)
		}
	}
	json.NewEncoder(w).Encode(reports)
}

func setReports(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	defer r.Body.Close()
	var report Report
	if err := json.NewDecoder(r.Body).Decode(&report); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	report.UpdatedAt = time.Now()
	// who closed it: taken from the login, never from the request
	by := ""
	if s, ok := myUser(r); ok {
		by = s.Email
	}
	if report.Closed {
		report.ClosedBy, report.ClosedAt = by, nowText()
	} else {
		report.ClosedBy, report.ClosedAt = "", ""
	}
	if err := dbSetReports(ctx, &report); err != nil {
		http.Error(w, "Error saving reports", http.StatusInternalServerError)
		return
	}
	if report.Id > 0 { // every close / reopen is kept in the report's log (the admin sees the last one)
		action := "reopened"
		if report.Closed {
			action = "closed"
		}
		rdb.RPush(ctx, fmt.Sprintf("report:%d:log", report.Id), action+"|"+by+"|"+nowText())
	}

	var response Response
	response.Success = true
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}
