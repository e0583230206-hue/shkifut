package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"channel/msgslug"
	"github.com/go-chi/chi"
)

// Server-side SEO: the Angular app is a single page, so crawlers and link previews (WhatsApp, Telegram,
// Facebook) get their title / description / image from tags injected here into index.html.

const (
	defaultSiteName    = "שקיפות"
	defaultTitle       = "שקיפות - חדשות ועדכונים"
	defaultDescription = "שקיפות - ערוץ חדשות ועדכונים שוטפים. קראו את העדכונים האחרונים, והתחברו עם חשבון Google כדי לצפות בתמונות ובסרטונים ולהגיב."
)

type pageMeta struct {
	Title       string
	Description string
	Image       string // absolute URL
	Path        string // canonical path
	Type        string // og:type
	Body        string // plain-text content for crawlers without JavaScript
	NoIndex     bool
	JSONLD      string // structured data (NewsArticle) for a message page; empty elsewhere
}

// newsArticleJSON is the structured data of one published message, so a search engine sees a dated article with a headline
// and a publisher instead of only a block of text. Only the fields that are already public in the page are used.
func newsArticleJSON(headline, description, canonical, siteName string, published time.Time) string {
	doc := map[string]any{
		"@context":         "https://schema.org",
		"@type":            "NewsArticle",
		"headline":         truncate(headline, 110),
		"description":      description,
		"inLanguage":       "he",
		"mainEntityOfPage": canonical,
		"publisher":        map[string]any{"@type": "Organization", "name": siteName},
	}
	if !published.IsZero() {
		doc["datePublished"] = published.UTC().Format(time.RFC3339)
	}
	b, err := json.Marshal(doc) // escapes < > & as < etc., so the text cannot close the script tag
	if err != nil {
		return ""
	}
	return string(b)
}

// SPA routes that exist; anything else gets the app with a real 404 status.
var spaRoutes = map[string]bool{"/": true, "/login": true, "/my-messages": true, "/admin": true, "/review-queue": true, "/known-people": true, "/privacy": true, "/terms": true, "/accessibility": true, "/index.html": true}

var (
	embedRe     = regexp.MustCompile(`\[(?:image|video|audio|quote|gallery)-embedded#\]\(([^)]*)\)`)
	htmlTagRe   = regexp.MustCompile(`<[^>]+>`)
	imageRe     = regexp.MustCompile(`\[image-embedded#\]\(([^)\s]+)\)`)
	mdLinkRe    = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	mdMarkRe    = regexp.MustCompile("[*_`~>#|]+")
	spacesRe    = regexp.MustCompile(`\s+`)
	messageIDRe = regexp.MustCompile(`^[0-9]{1,12}$`)
)

func baseURL(r *http.Request) string {
	if publicURL != "" {
		return publicURL
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func absURL(r *http.Request, u string) string {
	if u == "" || strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return u
	}
	return baseURL(r) + "/" + strings.TrimLeft(u, "/")
}

// plainText turns a message's markdown into readable text (embeds and markup removed).
func plainText(md string) string {
	t := embedRe.ReplaceAllString(md, " ")
	t = htmlTagRe.ReplaceAllString(t, " ")
	t = mdLinkRe.ReplaceAllString(t, "$1")
	t = mdMarkRe.ReplaceAllString(t, " ")
	return strings.TrimSpace(spacesRe.ReplaceAllString(t, " "))
}

// thinMessage: a message with nothing a search engine could use: no text (only a picture or a video), a few words,
// or a bot command / bot status line that was posted by mistake. Such a page stays open for readers with a link,
// but it is marked noindex and left out of the sitemap, so Google does not count it as a duplicate of the home page.
func thinMessage(plain string) bool {
	if utf8.RuneCountInString(plain) < 15 {
		return true
	}
	return strings.HasPrefix(plain, "!") || strings.Contains(plain, "פורמט שגוי") || strings.Contains(plain, "שימוש נכון")
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

func channelMeta(ctx context.Context) (name, description, logo string) {
	c, _ := getChannelDetails(ctx)
	name, description, logo = c["name"], c["description"], c["logoUrl"]
	if name == "" {
		name = defaultSiteName
	}
	if description == "" {
		description = defaultDescription
	}
	return
}

func renderIndex(w http.ResponseWriter, r *http.Request, m pageMeta, status int) {
	content, err := os.ReadFile(filepath.Join(settingConfig.RootStaticFolder, "index.html"))
	if err != nil {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}
	e := html.EscapeString
	canonical := baseURL(r) + m.Path
	var head strings.Builder
	fmt.Fprintf(&head, "<title>%s</title>\n", e(m.Title))
	fmt.Fprintf(&head, "  <meta name=\"description\" content=\"%s\">\n", e(m.Description))
	fmt.Fprintf(&head, "  <link rel=\"canonical\" href=\"%s\">\n", e(canonical))
	if v := appVersion(); v != "" {
		fmt.Fprintf(&head, "  <meta name=\"app-version\" content=\"%s\">\n", e(v))
	}
	if googleSiteVerification != "" { // Google Search Console: proves that the site is ours
		fmt.Fprintf(&head, "  <meta name=\"google-site-verification\" content=\"%s\">\n", e(googleSiteVerification))
	}
	if noindexSite {
		head.WriteString("  <meta name=\"robots\" content=\"noindex, nofollow\">\n")
	} else if m.NoIndex {
		head.WriteString("  <meta name=\"robots\" content=\"noindex\">\n")
	}
	fmt.Fprintf(&head, "  <meta property=\"og:site_name\" content=\"%s\">\n", e(defaultSiteName))
	fmt.Fprintf(&head, "  <meta property=\"og:locale\" content=\"he_IL\">\n")
	fmt.Fprintf(&head, "  <meta property=\"og:type\" content=\"%s\">\n", e(m.Type))
	fmt.Fprintf(&head, "  <meta property=\"og:title\" content=\"%s\">\n", e(m.Title))
	fmt.Fprintf(&head, "  <meta property=\"og:description\" content=\"%s\">\n", e(m.Description))
	fmt.Fprintf(&head, "  <meta property=\"og:url\" content=\"%s\">\n", e(canonical))
	card := "summary"
	// While files need a login no page may mention the address of a file (a picture, a video, not even the logo if it is one).
	if settingConfig.RequireAuthForViewFiles && strings.Contains(m.Image, "/api/files/") {
		m.Image = ""
	}
	if m.Image != "" {
		fmt.Fprintf(&head, "  <meta property=\"og:image\" content=\"%s\">\n", e(m.Image))
		card = "summary_large_image"
	}
	fmt.Fprintf(&head, "  <meta name=\"twitter:card\" content=\"%s\">\n", card)
	if m.JSONLD != "" && !noindexSite && !m.NoIndex {
		fmt.Fprintf(&head, "  <script type=\"application/ld+json\">%s</script>\n", m.JSONLD)
	}

	// The original index.html has an empty <title></title> placeholder.
	content = bytes.Replace(content, []byte("<title></title>"), []byte(head.String()), 1)
	if m.Body != "" {
		noscript := fmt.Sprintf("<noscript><article><h1>%s</h1><p>%s</p></article></noscript>\n</body>", e(m.Title), e(m.Body))
		content = bytes.Replace(content, []byte("</body>"), []byte(noscript), 1)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	w.Write(content)
}

// serveSpaFile serves the app for every non-API path, with channel meta tags and a real 404 for unknown paths.
func serveSpaFile(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	name, description, logo := channelMeta(ctx)
	title := name
	if name == defaultSiteName {
		title = defaultTitle // no channel name set yet: a clearer title than the bare site name
	}
	if settingConfig.CustomTitle != "" {
		title = settingConfig.CustomTitle
	}
	m := pageMeta{Title: title, Description: description, Image: absURL(r, logo), Path: r.URL.Path, Type: "website"}
	status := http.StatusOK
	switch r.URL.Path {
	case "/privacy":
		m.Title, m.Description = "מדיניות פרטיות | "+name, "מדיניות הפרטיות של "+name
	case "/terms":
		m.Title, m.Description = "תנאי שימוש | "+name, "תנאי השימוש באתר "+name
	case "/accessibility":
		m.Title, m.Description = "הצהרת נגישות | "+name, "הצהרת הנגישות של האתר "+name
	case "/login", "/my-messages", "/admin", "/review-queue", "/known-people":
		m.NoIndex = true
	}
	isReviewLink := strings.HasPrefix(r.URL.Path, "/review/") && validFileId(strings.TrimPrefix(r.URL.Path, "/review/"))
	if isReviewLink { // the link in the "video waits for approval" notification (the app asks for login and the moderator privilege)
		m.NoIndex = true
	}
	if !spaRoutes[r.URL.Path] && !isReviewLink {
		status = http.StatusNotFound
		m.Title, m.NoIndex, m.Path = "הדף לא נמצא | "+name, true, "/"
	}
	renderIndex(w, r, m, status)
}

// serveMessagePage is the shareable address of a single message: /m/{id}/{slug} (and /m/{id}, which redirects there).
func serveMessagePage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	name, description, logo := channelMeta(ctx)
	id := chi.URLParam(r, "id")
	m := pageMeta{Title: name, Description: description, Image: absURL(r, logo), Path: "/m/" + id, Type: "article"}

	if !messageIDRe.MatchString(id) {
		m.NoIndex = true
		renderIndex(w, r, m, http.StatusNotFound)
		return
	}
	// With "require login" the content is private: previews show only the channel.
	if settingConfig.RequireAuth {
		m.NoIndex = true
		renderIndex(w, r, m, http.StatusOK)
		return
	}
	vals, err := rdb.HMGet(ctx, "messages:"+id, "text", "deleted", heldField, "timestamp").Result()
	text, _ := vals[0].(string)
	deleted, _ := vals[1].(string)
	if held, _ := vals[2].(string); held == "1" {
		text = "" // waits for a video to be approved: the same 404 as a message that does not exist
	}
	if err != nil || text == "" || deleted == "1" || deleted == "true" {
		m.Title, m.NoIndex = "ההודעה לא נמצאה | "+name, true
		status := http.StatusNotFound
		if err == nil && text != "" { // it existed and was deleted: "gone" lets search engines forget the address sooner than a 404
			status = http.StatusGone
		}
		renderIndex(w, r, m, status)
		return
	}
	plain := plainText(text)
	// The one address of a message is /m/<id>/<slug>; /m/<id> and a slug that is no longer the text's get a 301 to it.
	slug := msgslug.Slug(plain)
	canonical := msgslug.Path(id, slug)
	if r.URL.Path != msgslug.PlainPath(id, slug) {
		if r.URL.RawQuery != "" {
			canonical += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, canonical, http.StatusMovedPermanently)
		return
	}
	m.Path = msgslug.Path(id, slug)
	if thinMessage(plain) {
		m.NoIndex = true
	}
	if plain != "" {
		m.Title = truncate(plain, 70) + " | " + name
		m.Description = truncate(plain, 200)
		m.Body = plain
		var published time.Time
		if ts, _ := vals[3].(string); ts != "" {
			if sec, err := strconv.ParseInt(ts, 10, 64); err == nil && sec > 0 {
				published = time.Unix(sec, 0)
			}
		}
		m.JSONLD = newsArticleJSON(plain, m.Description, baseURL(r)+m.Path, name, published)
	}
	// Preview image: the first image of the message. /api/files serves readers (and crawlers) only the
	// version they may see - blurred or regionally blurred when needed - so this never leaks an original.
	if im := imageRe.FindStringSubmatch(text); im != nil {
		m.Image = absURL(r, im[1])
	}
	renderIndex(w, r, m, http.StatusOK)
}

func serveRobots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if privateSite || noindexSite {
		fmt.Fprint(w, "User-agent: *\nDisallow: /\n")
		return
	}
	// The texts are public and the page loads them from /api/messages, so that stays open for crawlers (a crawler that renders the page
	// needs it). Files, the admin API, the live stream, login and review pages are closed.
	files := "Disallow: /api/files/\n"
	if !settingConfig.RequireAuthForViewFiles {
		files = "Allow: /api/files/\n" // files are public: crawlers may see them (as before)
	}
	fmt.Fprintf(w, "User-agent: *\n%sDisallow: /api/admin/\nDisallow: /api/events\nDisallow: /api/user-info\nDisallow: /api/contact\nDisallow: /api/reactions/\nDisallow: /auth/\nDisallow: /login\nDisallow: /review/\nDisallow: /review-queue\nDisallow: /known-people\n\nSitemap: %s/sitemap.xml\n", files, baseURL(r))
}

// serveSitemap lists the home page, static pages and the latest 5000 published messages.
func serveSitemap(w http.ResponseWriter, r *http.Request) {
	if noindexSite { // NOINDEX_SITE: there is no sitemap
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	base := baseURL(r)
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, p := range []string{"/", "/privacy", "/terms", "/accessibility"} {
		fmt.Fprintf(&b, "  <url><loc>%s%s</loc></url>\n", base, p)
	}
	if !settingConfig.RequireAuth {
		members, _ := rdb.ZRevRangeWithScores(ctx, "m_times:1", 0, 4999).Result()
		for _, z := range members {
			key, _ := z.Member.(string)
			id := strings.TrimPrefix(key, "messages:")
			if _, err := strconv.Atoi(id); err != nil {
				continue
			}
			vals, _ := rdb.HMGet(ctx, key, "text", "deleted", heldField).Result()
			if len(vals) < 3 {
				continue
			}
			if h, _ := vals[2].(string); h == "1" {
				continue // waits for a video to be approved
			}
			if d, _ := vals[1].(string); d == "1" || d == "true" {
				continue
			}
			text, _ := vals[0].(string)
			if thinMessage(plainText(text)) {
				continue
			}
			lastmod := time.Unix(int64(z.Score), 0).UTC().Format("2006-01-02")
			fmt.Fprintf(&b, "  <url><loc>%s%s</loc><lastmod>%s</lastmod></url>\n", base, html.EscapeString(msgslug.Path(id, msgslug.Slug(plainText(text)))), lastmod)
		}
	}
	b.WriteString("</urlset>\n")
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Write([]byte(b.String()))
}
