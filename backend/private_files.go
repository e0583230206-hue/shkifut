package main

// Private files: attached in personal conversations (contacts and reports, and their replies).
// They are NOT blurred or moderated: blurring is for the public channel only (the owner's decision).
// But they are never public: a private file is served only to
//   - the person who uploaded it,
//   - staff who read the conversations (the Moderator privilege, the same check as /api/admin/contact and /reports),
//   - the owner of the conversation (contact or report) it was attached to.
// Other staff flags (admin / reviewer / writer alone) do not open them: a role does not give access to the inbox.
// Only safe types are accepted: pictures, video, sound and PDF (the type is taken from the content, not the name).

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	stdmime "mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi"
	"github.com/redis/go-redis/v9"
)

const privateFileMaxBytes = int64(25 << 20)

var (
	privateFileID    = regexp.MustCompile(`^[0-9a-f]{32}$`)
	privateFileLink  = regexp.MustCompile(`/api/my/files/([0-9a-f]{32})`)
	privateFileTypes = map[string]bool{
		"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true,
		"video/mp4": true, "video/webm": true,
		"audio/mpeg": true, "audio/mp4": true, "audio/wav": true, "audio/wave": true, "application/ogg": true,
		"application/pdf": true,
	}
	errBadFile                = errors.New("a file in the message is missing or not yours")
	errPrivateCleanupDisabled = errors.New("private file deletion disabled: atomic attachment/deletion protocol required")
)

func privateFileKey(id string) string  { return "pfile:" + id }
func privateFileDir() string           { return filepath.Join(rootUploadPath, "private") }
func privateFilePath(id string) string { return filepath.Join(privateFileDir(), id) }

// canViewPrivateFile: the rule in one place (tested). attached is "report:<id>" or "contact:<id>", or empty.
func canViewPrivateFile(ctx context.Context, s Session, staff bool, meta map[string]string) bool {
	if staff || (s.ID != "" && meta["owner"] == s.ID) {
		return true
	}
	kind, id, ok := strings.Cut(meta["attached"], ":")
	if !ok || s.ID == "" {
		return false
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return false
	}
	_, _, mine := loadOwned(ctx, s, kind, n)
	return mine
}

// privateFilesIn: the ids of the private files a text refers to (each id once).
func privateFilesIn(text string) []string {
	seen := map[string]bool{}
	var ids []string
	for _, m := range privateFileLink.FindAllStringSubmatch(text, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			ids = append(ids, m[1])
		}
	}
	return ids
}

// checkPrivateFilesOwned: every file in the text exists and was uploaded by this person, and is not yet in a conversation.
func checkPrivateFilesOwned(ctx context.Context, s Session, text string) error {
	for _, id := range privateFilesIn(text) {
		meta, err := rdb.HGetAll(ctx, privateFileKey(id)).Result()
		if err != nil || len(meta) == 0 {
			return errBadFile
		}
		if meta["owner"] != s.ID {
			return errBadFile
		}
		if meta["attached"] != "" {
			return errBadFile // a file belongs to one conversation only
		}
	}
	return nil
}

// linkPrivateFiles: after the message is saved, the files it carries are tied to that conversation.
func linkPrivateFiles(ctx context.Context, text, item string) {
	for _, id := range privateFilesIn(text) {
		rdb.HSet(ctx, privateFileKey(id), "attached", item)
		rdb.ZRem(ctx, "pfile:pending", id)
	}
}

// privateFileEmbedLines: validates the ids (at most 4, each this person's own unattached upload) and returns
// one embed line per file, in the same form the conversations use. Empty input gives an empty result.
func privateFileEmbedLines(ctx context.Context, s Session, ids []string) (string, error) {
	if len(ids) == 0 {
		return "", nil
	}
	if len(ids) > 4 {
		return "", errBadFile
	}
	var unique []string
	seen := map[string]bool{}
	var links []string
	for _, id := range ids {
		if !privateFileID.MatchString(id) {
			return "", errBadFile
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
		links = append(links, "/api/my/files/"+id)
	}
	if err := checkPrivateFilesOwned(ctx, s, strings.Join(links, "\n")); err != nil {
		return "", err
	}
	var lines []string
	for _, id := range unique {
		meta, err := rdb.HGetAll(ctx, privateFileKey(id)).Result()
		if err != nil || len(meta) == 0 {
			return "", errBadFile
		}
		link := "/api/my/files/" + id
		if kind := privateKind(meta["mime"]); kind == "file" {
			lines = append(lines, "["+meta["name"]+"]("+link+")")
		} else {
			lines = append(lines, "["+kind+"-embedded#]("+link+")")
		}
	}
	return strings.Join(lines, "\n"), nil
}

// privateKind: the picture / video / audio / file kind of a stored type.
func privateKind(mime string) string {
	switch {
	case strings.HasPrefix(mime, "image/"):
		return "image"
	case strings.HasPrefix(mime, "video/"):
		return "video"
	case strings.HasPrefix(mime, "audio/") || mime == "application/ogg":
		return "audio"
	}
	return "file"
}

// POST /api/my/files: any logged-in person (staff included) uploads a private file; the reply carries its link.
func uploadPrivateFile(w http.ResponseWriter, r *http.Request) {
	s, ok := myUser(r)
	if !ok || s.ID == "" {
		http.Error(w, "login required", http.StatusUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, privateFileMaxBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		http.Error(w, "file too large", http.StatusRequestEntityTooLarge)
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, h, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "file required", http.StatusBadRequest)
		return
	}
	defer f.Close()
	if h.Size <= 0 || h.Size > privateFileMaxBytes {
		http.Error(w, "file too large", http.StatusRequestEntityTooLarge)
		return
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	mime := http.DetectContentType(head[:n])
	if !privateFileTypes[mime] {
		http.Error(w, "file type not allowed", http.StatusUnsupportedMediaType)
		return
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	id := hex.EncodeToString(random)
	if err := os.MkdirAll(privateFileDir(), 0700); err != nil {
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	out, err := os.OpenFile(privateFilePath(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	_, err = out.Write(head[:n])
	var written int64
	if err == nil {
		written, err = io.Copy(out, io.LimitReader(f, privateFileMaxBytes-int64(n)+1))
	}
	closeErr := out.Close()
	if err != nil || closeErr != nil || written+int64(n) > privateFileMaxBytes {
		os.Remove(privateFilePath(id))
		http.Error(w, "could not save file", http.StatusBadRequest)
		return
	}
	name := filepath.Base(strings.ReplaceAll(h.Filename, "\\", "/"))
	if len([]rune(name)) > 150 {
		name = string([]rune(name)[:150])
	}
	size := written + int64(n)
	if err := rdb.HSet(r.Context(), privateFileKey(id), "name", name, "mime", mime, "size", size, "owner", s.ID, "attached", "").Err(); err != nil {
		os.Remove(privateFilePath(id))
		http.Error(w, "could not save file", http.StatusInternalServerError)
		return
	}
	rdb.ZAdd(r.Context(), "pfile:pending", redis.Z{Score: float64(time.Now().Unix()), Member: id})
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"id": id, "name": name, "mime": mime, "kind": privateKind(mime), "url": "/api/my/files/" + id})
}

// GET /api/my/files/{id}: checked on every request; never cached, never public.
func servePrivateFile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	id := chi.URLParam(r, "id")
	if !privateFileID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	s, ok := myUser(r)
	if !ok {
		http.Error(w, "login required", http.StatusUnauthorized)
		return
	}
	meta, err := rdb.HGetAll(r.Context(), privateFileKey(id)).Result()
	if err != nil || len(meta) == 0 || !canViewPrivateFile(r.Context(), s, checkPrivilege(r, Moderator), meta) {
		http.NotFound(w, r) // the same answer for "missing" and "not yours"
		return
	}
	mime := meta["mime"]
	inline := strings.HasPrefix(mime, "image/") || strings.HasPrefix(mime, "video/") || strings.HasPrefix(mime, "audio/") || mime == "application/ogg"
	disposition := "attachment"
	if inline {
		disposition = "inline"
	}
	f, err := os.Open(privateFilePath(id))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.Header().Set("Content-Disposition", stdmime.FormatMediaType(disposition, map[string]string{"filename": meta["name"]}))
	http.ServeContent(w, r, "", time.Time{}, f)
}

// Uploads that no conversation took (the person picked a file and did not send): removed after a week.
// Only files with no conversation link are ever touched; a linked file is never deleted here.
// Deletion and the automatic job are disabled pending atomic attachment/deletion.
const privateFileOrphanAge = 7 * 24 * time.Hour

// cleanupPrivateUploads is read-only. Requests to apply deletion fail before any I/O.
func cleanupPrivateUploads(ctx context.Context, now time.Time, apply bool) (int, error) {
	// Fail closed even if a caller or environment accidentally requests deletion.
	// Validation, conversation saving and linkPrivateFiles are separate operations;
	// checking attached before os.Remove cannot protect a concurrent attachment.
	if apply {
		return 0, errPrivateCleanupDisabled
	}
	cutoff := strconv.FormatInt(now.Add(-privateFileOrphanAge).Unix(), 10)
	ids, err := rdb.ZRangeByScore(ctx, "pfile:pending", &redis.ZRangeBy{Min: "-inf", Max: cutoff}).Result()
	if err != nil {
		return 0, err
	}
	found := 0
	for _, id := range ids {
		if !privateFileID.MatchString(id) {
			continue
		}
		meta, err := rdb.HGetAll(ctx, privateFileKey(id)).Result()
		if err != nil {
			continue
		}
		if len(meta) == 0 {
			continue
		}
		if meta["attached"] != "" {
			continue
		}
		found++
		log.Printf("private upload %s is unused for a week (report only; deletion disabled)", id)
	}
	return found, nil
}

// startPrivateCleanup intentionally starts no job, regardless of the environment.
func startPrivateCleanup() {
	// No automatic job until attachment and deletion share an atomic protocol.
	// Keep the diagnostic function available for explicit read-only inspection.
	if os.Getenv("PRIVATE_FILES_CLEANUP") == "on" {
		log.Println(errPrivateCleanupDisabled)
	}
}
