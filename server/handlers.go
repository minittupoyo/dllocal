package main

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"detail": msg})
}

func failErr(w http.ResponseWriter, err error) {
	if e, ok := err.(*apiErr); ok {
		fail(w, e.Status, e.Msg)
		return
	}
	log.Printf("error: %v", err)
	fail(w, http.StatusInternalServerError, "サーバーエラー: "+err.Error())
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", a.logout)
	mux.HandleFunc("GET /api/session", a.session)
	mux.HandleFunc("GET /api/version", a.versionH)
	mux.Handle("GET /api/openapi.json", gzipMW(http.HandlerFunc(a.openapiH)))
	mux.HandleFunc("POST /api/token/refresh", a.refreshToken)
	mux.HandleFunc("POST /api/upload", a.upload)
	mux.HandleFunc("POST /api/scan", a.startScan)
	mux.HandleFunc("GET /api/scan", a.scanStatus)
	mux.Handle("GET /api/works", gzipMW(http.HandlerFunc(a.listWorksH)))
	mux.Handle("GET /api/works/{id}", gzipMW(a.withWork(a.getWorkH)))
	mux.Handle("PATCH /api/works/{id}", a.withWork(a.patchWork))
	mux.Handle("POST /api/works/{id}/refresh", a.withWork(a.refresh))
	mux.Handle("DELETE /api/works/{id}", a.withWork(a.deleteWork))
	mux.Handle("GET /api/works/{id}/tracks", a.withWork(a.tracksH))
	mux.Handle("GET /api/works/{id}/progress", a.withWork(a.getProgressH))
	mux.Handle("PUT /api/works/{id}/progress", a.withWork(a.putProgressH))
	mux.Handle("DELETE /api/works/{id}/progress", a.withWork(a.deleteProgressH))
	mux.HandleFunc("GET /api/progress", a.recentProgressH)
	mux.Handle("PUT /api/works/{id}/state", a.withWork(a.putStateH))
	mux.Handle("GET /api/works/{id}/cover", a.withWork(a.coverH))
	mux.HandleFunc("GET /api/facets", a.facetsH)
	mux.Handle("GET /api/sync", gzipMW(http.HandlerFunc(a.syncH)))
	mux.HandleFunc("GET /api/collections", a.listCollectionsH)
	mux.HandleFunc("POST /api/collections", a.createCollectionH)
	mux.Handle("GET /api/collections/{cid}", a.withCollection(a.getCollectionH))
	mux.Handle("PATCH /api/collections/{cid}", a.withCollection(a.renameCollectionH))
	mux.Handle("DELETE /api/collections/{cid}", a.withCollection(a.deleteCollectionH))
	mux.Handle("PUT /api/collections/{cid}/works", a.withCollection(a.setCollectionWorksH))
	mux.Handle("POST /api/collections/{cid}/works", a.withCollection(a.addCollectionWorkH))
	mux.Handle("DELETE /api/collections/{cid}/works/{id}", a.withCollection(a.removeCollectionWorkH))
	mux.Handle("/library/", http.StripPrefix("/library/", http.FileServer(noListFS{http.Dir(a.lib)})))
	mux.Handle("/", gzipMW(http.HandlerFunc(a.spa)))
	return recoverMW(accessLog(a.requireAuth(mux)))
}

func (a *App) listWorksH(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	q := listQuery{
		Search: v.Get("q"), Sort: v.Get("sort"), Maker: v.Get("maker"), Genre: v.Get("genre"),
		Creator: v.Get("creator"), WorkType: v.Get("work_type"), Age: v.Get("age"),
		Status: v.Get("status"), Brief: v.Get("brief") == "1", Favorite: v.Get("favorite") == "1",
	}
	q.Collection, _ = strconv.Atoi(v.Get("collection"))
	q.Limit, _ = strconv.Atoi(v.Get("limit"))
	q.Limit = min(max(q.Limit, 0), 500)
	q.Offset, _ = strconv.Atoi(v.Get("offset"))
	q.Offset = max(q.Offset, 0)
	works, total, err := a.listWorks(q)
	if err != nil {
		failErr(w, err)
		return
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(total))
	writeJSON(w, 200, works)
}

func (a *App) withWork(h func(http.ResponseWriter, *http.Request, Work)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err == nil {
			var work Work
			if work, err = a.getWork(id); err == nil {
				h(w, r, work)
				return
			}
		}
		fail(w, http.StatusNotFound, "Not Found")
	})
}

type fileEntry struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func (a *App) workFiles(id int64) []fileEntry {
	base := filepath.Join(a.lib, "w"+itoa(id))
	files := []fileEntry{}
	filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == ".cover.jpg" {
			return nil
		}
		if info, err := d.Info(); err == nil {
			rel, _ := filepath.Rel(base, p)
			files = append(files, fileEntry{filepath.ToSlash(rel), info.Size()})
		}
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files
}

func (a *App) getWorkH(w http.ResponseWriter, r *http.Request, work Work) {
	files := a.workFiles(work.ID)
	cids := []int64{}
	if rows, err := a.db.Query("SELECT collection_id FROM collection_items WHERE work_id=?", work.ID); err == nil {
		for rows.Next() {
			var id int64
			rows.Scan(&id)
			cids = append(cids, id)
		}
		rows.Close()
	}
	writeJSON(w, 200, struct {
		Work
		Files         []fileEntry `json:"files"`
		CollectionIDs []int64     `json:"collection_ids"`
	}{work, files, cids})
}

func (a *App) patchWork(w http.ResponseWriter, r *http.Request, work Work) {
	var body struct {
		Title     *string `json:"title"`
		Maker     *string `json:"maker"`
		ProductID *string `json:"product_id"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		fail(w, http.StatusUnprocessableEntity, "invalid body")
		return
	}
	set := func(col string, v *string) {
		if v != nil {
			a.db.Exec("UPDATE works SET "+col+"=? WHERE id=?", nullableCol(col, strings.TrimSpace(*v)), work.ID)
		}
	}
	set("title", body.Title)
	set("maker", body.Maker)
	set("product_id", body.ProductID)
	updated, _ := a.getWork(work.ID)
	writeJSON(w, 200, updated)
}

// title is NOT NULL; the other editable columns store "" as NULL.
func nullableCol(col, v string) any {
	if col == "title" {
		return v
	}
	return nullable(v)
}

func (a *App) refresh(w http.ResponseWriter, r *http.Request, work Work) {
	if work.ProductID == nil || *work.ProductID == "" {
		fail(w, http.StatusBadRequest, "作品IDが未設定です")
		return
	}
	ok, err := a.applyMeta(work.ID, strings.ToUpper(*work.ProductID))
	if err != nil {
		failErr(w, err)
		return
	}
	if !ok {
		fail(w, http.StatusNotFound, "DLsiteでメタデータが見つかりませんでした")
		return
	}
	updated, _ := a.getWork(work.ID)
	writeJSON(w, 200, updated)
}

func (a *App) deleteWork(w http.ResponseWriter, r *http.Request, work Work) {
	a.conv.files.Lock()
	defer a.conv.files.Unlock()
	os.RemoveAll(filepath.Join(a.lib, "w"+itoa(work.ID)))
	a.db.Exec("DELETE FROM works WHERE id=?", work.ID)
	a.db.Exec("DELETE FROM progress WHERE work_id=?", work.ID)
	a.db.Exec("DELETE FROM collection_items WHERE work_id=?", work.ID)
	a.db.Exec("DELETE FROM track_meta WHERE work_id=?", work.ID)
	a.db.Exec("DELETE FROM conversions WHERE work_id=?", work.ID)
	a.removeThumbs(work.ID)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

type importResult struct {
	Name  string `json:"name"`
	Work  *Work  `json:"work,omitempty"`
	Error string `json:"error,omitempty"`
}

func (a *App) importOne(path, name string) importResult {
	work, _, err := a.importArchive(path, name, nil)
	if err != nil {
		if e, ok := err.(*apiErr); ok {
			return importResult{Name: name, Error: e.Msg}
		}
		log.Printf("import %s: %v", name, err)
		return importResult{Name: name, Error: "サーバーエラー: " + err.Error()}
	}
	return importResult{Name: name, Work: &work}
}

func (a *App) upload(w http.ResponseWriter, r *http.Request) {
	mr, err := r.MultipartReader()
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, "multipart required")
		return
	}
	results := []importResult{}
	for {
		part, err := mr.NextPart()
		if err != nil {
			break
		}
		if part.FormName() != "files" || part.FileName() == "" {
			continue
		}
		results = append(results, a.saveAndImport(part))
	}
	writeJSON(w, 200, results)
}

func (a *App) saveAndImport(part *multipart.Part) importResult {
	name := path.Base(strings.ReplaceAll(part.FileName(), "\\", "/"))
	tmp, err := os.CreateTemp(a.tmp, "upload-*"+path.Ext(name))
	if err != nil {
		return importResult{Name: name, Error: "サーバーエラー: " + err.Error()}
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, part)
	tmp.Close()
	if err != nil {
		return importResult{Name: name, Error: "アップロードに失敗しました: " + err.Error()}
	}
	return a.importOne(tmp.Name(), name)
}

// spa serves the built frontend, falling back to index.html for client routes.
func (a *App) spa(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		fail(w, http.StatusNotFound, "Not Found")
		return
	}
	p := path.Clean("/" + r.URL.Path)
	f := filepath.Join(a.static, filepath.FromSlash(p))
	if info, err := os.Stat(f); err == nil && info.Mode().IsRegular() && p != "/index.html" {
		if strings.HasPrefix(p, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.ServeFile(w, r, f)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, filepath.Join(a.static, "index.html"))
}

// noListFS disables directory listings for the library file server.
type noListFS struct{ fs http.FileSystem }

func (n noListFS) Open(name string) (http.File, error) {
	f, err := n.fs.Open(name)
	if err != nil {
		return nil, err
	}
	if info, err := f.Stat(); err != nil || info.IsDir() {
		f.Close()
		return nil, os.ErrNotExist
	}
	return f, nil
}

// --- middleware ---

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		if r.URL.Path != "/healthz" && !strings.HasPrefix(r.URL.Path, "/assets/") {
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

func recoverMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil && v != http.ErrAbortHandler {
				log.Printf("panic: %v", v)
				fail(w, http.StatusInternalServerError, fmt.Sprintf("サーバーエラー: %v", v))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type gzipWriter struct {
	http.ResponseWriter
	gz    *gzip.Writer
	wrote bool
}

func compressible(ct string) bool {
	for _, p := range []string{"text/", "application/json", "application/javascript", "image/svg+xml", "application/manifest+json"} {
		if strings.HasPrefix(ct, p) {
			return true
		}
	}
	return false
}

func (g *gzipWriter) WriteHeader(code int) {
	if g.wrote {
		return
	}
	g.wrote = true
	h := g.Header()
	if code == 200 && h.Get("Content-Encoding") == "" && compressible(h.Get("Content-Type")) {
		h.Del("Content-Length")
		h.Set("Content-Encoding", "gzip")
		g.gz = gzip.NewWriter(g.ResponseWriter)
	}
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipWriter) Write(b []byte) (int, error) {
	if !g.wrote {
		if g.Header().Get("Content-Type") == "" {
			g.Header().Set("Content-Type", http.DetectContentType(b))
		}
		g.WriteHeader(200)
	}
	if g.gz != nil {
		return g.gz.Write(b)
	}
	return g.ResponseWriter.Write(b)
}

func gzipMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || r.Header.Get("Range") != "" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Add("Vary", "Accept-Encoding")
		gw := &gzipWriter{ResponseWriter: w}
		defer func() {
			if gw.gz != nil {
				gw.gz.Close()
			}
		}()
		next.ServeHTTP(gw, r)
	})
}
