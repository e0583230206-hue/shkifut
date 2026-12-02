package main

import (
	"encoding/gob"
	"log"
	"net/http"
	_ "net/http/pprof"
	"os"

	"github.com/boj/redistore"
	"github.com/go-chi/chi"
	"github.com/go-chi/chi/middleware"
)

var rootStaticFolder = os.Getenv("ROOT_STATIC_FOLDER")

func protectedWithPrivilege(Privilege Privilege, handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !checkPrivilege(r, Privilege) {
			http.Error(w, "User not authorized or not privilege", http.StatusUnauthorized)
			return
		}
		handler(w, r)
	}
}

// headAsGet answers HEAD with the GET handler (the body is dropped by net/http). The live-update stream is the one exception:
// a HEAD there would open a stream that nobody reads.
func headAsGet(next http.Handler) http.Handler {
	withHead := middleware.GetHead(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead && r.URL.Path == "/api/events" {
			w.Header().Set("Allow", "GET")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		withHead.ServeHTTP(w, r)
	})
}

func ifRequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check every time
		if settingConfig.RequireAuth {
			checkLogin(next).ServeHTTP(w, r)
		} else {
			next.ServeHTTP(w, r)
		}
	})
}

func main() {
	gob.Register(Session{})
	checkProductionConfig()
	initializePrivilegeUsers()
	go statLogger()
	startModeration()
	startManualVideoWorker() // MANUAL_BLUR_VIDEO: the one worker that renders manual videos (does nothing while the flag is off)
	startMediaCleanup()
	startPresenceCleanup()
	startStaffCleanup()
	startPrivateCleanup()
	go sweepHeldMessages()                  // HOLD_VIDEOS_UNTIL_APPROVED: releases held messages whose videos were approved while the backend was down
	backfillOnStartup()                     // BACKFILL_FILE_INDEX=1 only: builds the file index once (file_msgs_index.go)
	warmWaiting()                           // the first count of what waits for an approver is done now, not at the first page that asks
	go dropPendingChecksOfDeletedMessages() // checks that wait for files whose messages were all deleted are not queued again

	var err error
	store, err = redistore.NewRediStore(10, redisType, redisAddr, "", redisPass, []byte(secretKey))
	if err != nil {
		panic(err)
	}
	store.SetMaxAge(60 * 60 * 24 * 30)
	store.Options.HttpOnly = true
	store.Options.SameSite = http.SameSiteLaxMode
	store.Options.Secure = isProduction // HTTPS only in production
	defer store.Close()

	r := chi.NewRouter()
	r.Use(middleware.RealIP) // client IP from nginx (X-Real-IP); the backend only listens on localhost in production
	r.Use(headAsGet)         // HEAD works wherever GET does (link checkers, previews, monitors); it used to be a 405
	r.Use(middleware.Logger)
	r.Use(securityHeaders)
	r.Use(privateAccess) // ALLOWED_EMAILS: closed site, enforced here for every route (access.go)

	// Protected with api key
	r.Post("/api/import/post", addNewPost)
	r.Post("/api/import/upload", importUpload)
	r.Post("/api/import/delete", importDeleteMessage)
	r.Post("/api/contact", submitContact)

	if devLoginEnabled {
		log.Println("WARNING: DEV_LOGIN is enabled - /auth/dev-login bypasses Google OAuth. Never enable this in production.")
		r.Get("/auth/dev-login", devLogin)
	}

	r.Get("/auth/google", getGoogleAuthValues)
	r.Post("/auth/login", login)
	r.Post("/auth/logout", logout)
	r.Get("/assets/favicon.ico", getFavicon)
	r.Get("/favicon.ico", getFavicon)
	r.Get("/apple-touch-icon.png", getAppleTouchIcon)

	r.Group(func(r chi.Router) {
		r.Use(checkLogin)
		r.Post("/api/reactions/set-reactions", setReactions)
		r.Post("/api/messages/report", reportMessage)
		r.Get("/api/my/messages", getMyMessages) // the personal area: only his own reports and contact messages
		r.Post("/api/my/messages/seen", markMyReplySeen)
		r.Post("/api/my/messages/reply", postMyReply)
		r.Post("/api/my/files", uploadPrivateFile)    // private attachments of personal conversations (never public)
		r.Get("/api/my/files/{id}", servePrivateFile) // checked per request: uploader, staff, or the conversation's owner
		r.Get("/api/my/summary", getMySummary)
		r.Get("/api/staff/messages", protectedWithStaff(getStaffMessages))
		r.Post("/api/staff/messages", protectedWithStaff(sendStaffMessage))
		r.Get("/api/staff/summary", protectedWithStaff(staffSummary))
		r.Post("/api/staff/seen", protectedWithStaff(markStaffSeen))
		r.Post("/api/staff/upload", protectedWithStaff(uploadStaffFile))
		r.Get("/api/staff/files/{id}", protectedWithStaff(serveStaffFile))
		r.Post("/api/staff/messages/{id}/like", protectedWithStaff(toggleStaffLike)) // 👍 in the staff chat (staff_likes.go)
		r.Get("/api/staff/likes", protectedWithStaff(getStaffLikes))
		r.Get("/api/staff/people", protectedWithStaff(getStaffPeople)) // the names for @ in the staff chat (staff_social.go)
		r.Get("/api/my/saved", getSaved)
		r.Post("/api/my/saved", updateSaved)
		r.Get("/api/my/preferences", getPersonalPreferences)
		r.Post("/api/my/preferences", setPersonalPreferences)
		r.Get("/api/my/broadcasts", getMyBroadcasts)
		r.Post("/api/my/broadcasts/seen", markBroadcastsSeen)
		r.Post("/api/polls/vote", votePoll)
		r.Get("/api/polls/mine", myVotes)
	})

	r.Group(func(r chi.Router) {
		r.Use(ifRequireAuth)
		r.Get("/firebase-messaging-sw.js", getFirebaseMessagingSW)
		r.Route("/api", func(api chi.Router) {
			api.Get("/ads/settings", getAdsSettings)
			api.Get("/emojis/list", getEmojisList)
			api.Get("/channel/notifications-config", getNotificationsConfig)
			api.Post("/channel/notifications-subscribe", subscribeNotifications)
			api.Post("/channel/notifications-unsubscribe", unsubscribeNotifications)

			api.Get("/channel/info", getChannelInfo)
			api.Get("/version", getAppVersion) // the page asks it now and then and offers a refresh when the frontend was updated
			api.Get("/messages", withPresence(getMessages))
			api.Get("/messages/search", searchMessages)
			api.Get("/messages/pinned", getPinnedMessages)
			api.Get("/messages/{id}", getMessage) // one message: the page /m/<id> shows it (no redirect to the channel)
			api.Get("/topics", getTopics)
			api.Get("/events", getEvents)
			api.Get("/files/{fileid}", serveFile)
			api.Get("/files/{fileid}/moderation", getFileModeration)
			api.Get("/user-info", withPresence(getUserInfo))

			api.Route("/admin", func(protected chi.Router) {
				// ⚠️ WARNING: Route not check privilege use protectedWithPrivilege to check privilege.

				protected.Post("/new", protectedWithPrivilege(Writer, addMessage))
				protected.Post("/edit-message", protectedWithPrivilege(Writer, updateMessage))
				protected.Get("/delete-message/{id}", protectedWithPrivilege(Writer, deleteMessage))
				protected.Post("/pin", protectedWithPrivilege(Writer, setPinned))
				protected.Post("/topics", protectedWithPrivilege(Moderator, setTopics))
				protected.Post("/polls/close", protectedWithPrivilege(Writer, closePoll))
				protected.Post("/upload", protectedWithPrivilege(Writer, uploadFile))
				protected.Get("/scheduled-messages/get", protectedWithPrivilege(Writer, getScheduledMessages))
				protected.Post("/scheduled-messages/update", protectedWithPrivilege(Writer, updateScheduledMessages))

				protected.Post("/edit-channel-info", protectedWithPrivilege(Moderator, editChannelInfo))
				protected.Get("/statistics", protectedWithPrivilege(Moderator, getStatistics))
				protected.Post("/set-emojis", protectedWithPrivilege(Moderator, setEmojis))
				protected.Post("/files/moderation", protectedWithMediaModerator(setFileModeration))
				protected.Post("/files/reprocess", protectedWithMediaModerator(reprocessFile))
				protected.Get("/files/{fileid}/figures", protectedWithApprover(getFigures))
				protected.Get("/files/{fileid}/figures/{name}", protectedWithApprover(getFigureCrop))
				protected.Post("/files/{fileid}/figures", protectedWithApprover(setFigures))
				protected.Post("/files/{fileid}/approve", protectedWithApprover(approveVideo))
				protected.Get("/hold/waiting", protectedWithApprover(getWaiting)) // the banner: videos and images that wait for a decision
				// KNOWN_PEOPLE: the list of known people (known_people.go); approvers only
				protected.Get("/known-people", protectedWithApprover(getKnownPeople))
				protected.Post("/known-people", protectedWithApprover(addKnownPerson))
				protected.Patch("/known-people/{id}", protectedWithApprover(updateKnownPerson))
				protected.Delete("/known-people/{id}", protectedWithApprover(deleteKnownPerson))
				protected.Post("/files/{fileid}/unnamed-dismiss", protectedWithApprover(dismissUnnamed))
				// the review page: the whole message of a waiting file, and deleting it from there (review_message.go)
				protected.Get("/review/file-message/{fileid}", protectedWithApprover(getReviewFileMessage))
				protected.Post("/review/delete-message", protectedWithApprover(deleteReviewMessage))
				// MANUAL_BLUR (off by default): draw blur shapes on an image; owners and approvers only (404 while the flag is off)
				protected.Get("/files/{fileid}/manual-blur", protectedWithManualBlur(getManualBlur))
				protected.Post("/files/{fileid}/manual-blur", protectedWithManualBlur(setManualBlur))
				protected.Delete("/files/{fileid}/manual-blur", protectedWithManualBlur(deleteManualBlur))
				// "who is blurring this file now": a mark for the other moderators, not a lock (manual_editing.go)
				protected.Post("/files/{fileid}/manual-blur/editing", protectedWithManualBlur(manualEditingHere))
				protected.Delete("/files/{fileid}/manual-blur/editing", protectedWithManualBlur(manualEditingLeft))
				protected.Get("/manual-editing", protectedWithManualBlur(getManualEditing))
				protected.Get("/presence", protectedWithPrivilege(Moderator, getPresence)) // "מנהל 1" and the owner (not "מנהל 2")
				protected.Get("/contact", protectedWithPrivilege(Moderator, getContactMessages))
				protected.Post("/contact/set", protectedWithPrivilege(Moderator, setContactHandled))
				protected.Post("/contact/reply", protectedWithPrivilege(Moderator, setContactReply))
				protected.Post("/reports/reply", protectedWithPrivilege(Moderator, setReportReply))
				protected.Get("/thread", protectedWithPrivilege(Moderator, getAdminThread))
				protected.Post("/broadcast", protectedWithPrivilege(Admin, createBroadcast)) // general message to every user: the owner only

				protected.Post("/statistics/reset", protectedWithPrivilege(Admin, resetStatistics))
				protected.Get("/privilegs-users/get-list", protectedWithPrivilege(Admin, getPrivilegeUsersList))
				protected.Post("/privilegs-users/set", protectedWithPrivilege(Admin, setPrivilegeUsers))
				protected.Get("/settings/get", protectedWithPrivilege(Admin, getSettings))
				protected.Post("/settings/set", protectedWithPrivilege(Admin, setSettings))
				// Reports: the owner and "מנהל 1" (like the contact messages)
				protected.Get("/reports/get", protectedWithPrivilege(Moderator, getReports))
				protected.Post("/reports/set", protectedWithPrivilege(Moderator, setReports))
				protected.Get("/inbox-counts", protectedWithPrivilege(Moderator, getInboxCounts))
				protected.Post("/media/cleanup", protectedWithPrivilege(Admin, mediaCleanupHandler))
			})
		})
	})

	if settingConfig.RootStaticFolder != "" {
		r.Handle("/assets/*", staticCache(http.StripPrefix("/assets/", http.FileServer(http.Dir(settingConfig.RootStaticFolder)))))
		// SEO: meta tags for link previews, a shareable page per message, sitemap and robots (seo.go)
		r.Get("/m/{id}", serveMessagePage)
		r.Get("/m/{id}/{slug}", serveMessagePage) // the same page under its readable address (serveMessagePage redirects a wrong slug)
		r.Get("/robots.txt", serveRobots)
		r.Get("/sitemap.xml", serveSitemap)
		r.NotFound(serveSpaFile)
	}

	go func() {
		log.Fatal(http.ListenAndServe("localhost:6060", nil))
	}()

	if err := http.ListenAndServe(":"+os.Getenv("SERVER_PORT"), r); err != nil {
		log.Fatal(err)
	}
}
