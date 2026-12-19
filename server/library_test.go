package main

import (
	"database/sql"
	"encoding/json"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func login(t *testing.T, a *App) string {
	rec := do(t, a.routes(), "POST", "/api/login", "", map[string]any{"password": "pw", "issue_token": true})
	var l struct{ Token string }
	json.Unmarshal(rec.Body.Bytes(), &l)
	return l.Token
}

func addWork(t *testing.T, a *App, title string, genres []string, creators map[string][]string) int64 {
	g, _ := json.Marshal(genres)
	c, _ := json.Marshal(creators)
	res, err := a.db.Exec(`INSERT INTO works (title, maker, genres, creators, added_at) VALUES (?,?,?,?,?)`,
		title, "M", string(g), string(c), "2026-01-01")
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func TestStateAndFacets(t *testing.T) {
	a := newTestApp(t)
	h, tok := a.routes(), login(t, a)
	w1 := addWork(t, a, "A", []string{"ASMR", "癒し"}, map[string][]string{"声優": {"X", "Y"}})
	addWork(t, a, "B", []string{"ASMR"}, map[string][]string{"声優": {"X"}})

	rec := do(t, h, "PUT", "/api/works/"+itoa(w1)+"/state", tok, map[string]any{"favorite": true, "rating": 4, "status": "finished"})
	var wk Work
	json.Unmarshal(rec.Body.Bytes(), &wk)
	if !wk.Favorite || wk.Rating != 4 || wk.Status == nil || *wk.Status != "finished" {
		t.Fatalf("state: %s", rec.Body)
	}
	for _, bad := range []map[string]any{{"rating": 6}, {"status": "nope"}} {
		if rec := do(t, h, "PUT", "/api/works/1/state", tok, bad); rec.Code != 422 {
			t.Errorf("%v: %d", bad, rec.Code)
		}
	}
	for q, want := range map[string]string{"favorite=1": "1", "status=finished": "1"} {
		if got := do(t, h, "GET", "/api/works?"+q, tok, nil).Header().Get("X-Total-Count"); got != want {
			t.Errorf("%s: %s", q, got)
		}
	}
	do(t, h, "PUT", "/api/works/1/state", tok, map[string]any{"status": ""})
	if w, _ := a.getWork(w1); w.Status != nil {
		t.Error("status not cleared")
	}

	rec = do(t, h, "GET", "/api/facets", tok, nil)
	var f struct {
		Total    int
		Genres   []facet
		Creators map[string][]facet
	}
	json.Unmarshal(rec.Body.Bytes(), &f)
	if f.Total != 2 || f.Genres[0] != (facet{"ASMR", 2}) || f.Creators["声優"][0] != (facet{"X", 2}) {
		t.Fatalf("facets: %s", rec.Body)
	}
}

func TestCollections(t *testing.T) {
	a := newTestApp(t)
	h, tok := a.routes(), login(t, a)
	w1 := addWork(t, a, "A", nil, nil)
	w2 := addWork(t, a, "B", nil, nil)
	w3 := addWork(t, a, "C", nil, nil)

	if rec := do(t, h, "POST", "/api/collections", tok, map[string]any{"name": " "}); rec.Code != 422 {
		t.Fatalf("empty name: %d", rec.Code)
	}
	rec := do(t, h, "POST", "/api/collections", tok, map[string]any{"name": "寝る前"})
	var c Collection
	json.Unmarshal(rec.Body.Bytes(), &c)
	if rec.Code != 201 || c.ID == 0 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	base := "/api/collections/" + itoa(c.ID)
	do(t, h, "POST", base+"/works", tok, map[string]any{"work_id": w1})
	do(t, h, "POST", base+"/works", tok, map[string]any{"work_id": w2})
	if rec := do(t, h, "POST", base+"/works", tok, map[string]any{"work_id": 999}); rec.Code != 422 {
		t.Errorf("unknown work: %d", rec.Code)
	}
	do(t, h, "PUT", base+"/works", tok, map[string]any{"work_ids": []int64{w3, w1, w3}})
	rec = do(t, h, "GET", base, tok, nil)
	json.Unmarshal(rec.Body.Bytes(), &c)
	if c.Count != 2 || len(c.Works) != 2 || c.Works[0].ID != w3 || c.Works[1].ID != w1 {
		t.Fatalf("order: %s", rec.Body)
	}
	if got := do(t, h, "GET", "/api/works?collection="+itoa(c.ID), tok, nil).Header().Get("X-Total-Count"); got != "2" {
		t.Errorf("collection filter: %s", got)
	}
	do(t, h, "DELETE", base+"/works/"+itoa(w3), tok, nil)
	do(t, h, "DELETE", "/api/works/"+itoa(w1), tok, nil)
	rec = do(t, h, "GET", base, tok, nil)
	json.Unmarshal(rec.Body.Bytes(), &c)
	if c.Count != 0 {
		t.Fatalf("after removals: %s", rec.Body)
	}
	do(t, h, "PATCH", base, tok, map[string]any{"name": "改名"})
	rec = do(t, h, "GET", "/api/collections", tok, nil)
	var list []Collection
	json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list) != 1 || list[0].Name != "改名" {
		t.Fatalf("list: %s", rec.Body)
	}
	do(t, h, "DELETE", base, tok, nil)
	if rec := do(t, h, "GET", base, tok, nil); rec.Code != 404 {
		t.Errorf("deleted: %d", rec.Code)
	}
}

func TestCoverThumb(t *testing.T) {
	a := newTestApp(t)
	h, tok := a.routes(), login(t, a)
	id := addWork(t, a, "A", nil, nil)
	if rec := do(t, h, "GET", "/api/works/"+itoa(id)+"/cover", tok, nil); rec.Code != 404 {
		t.Fatalf("no cover: %d", rec.Code)
	}
	dir := filepath.Join(a.lib, "w"+itoa(id))
	os.MkdirAll(dir, 0o755)
	f, _ := os.Create(filepath.Join(dir, ".cover.jpg"))
	jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 1000, 500)), nil)
	f.Close()
	a.db.Exec("UPDATE works SET cover='.cover.jpg' WHERE id=?", id)

	rec := do(t, h, "GET", "/api/works/"+itoa(id)+"/cover?w=200", tok, nil)
	img, err := jpeg.Decode(rec.Body)
	if rec.Code != 200 || err != nil || img.Bounds().Dx() != 320 || img.Bounds().Dy() != 160 {
		t.Fatalf("thumb: %d %v", rec.Code, err)
	}
	do(t, h, "DELETE", "/api/works/"+itoa(id), tok, nil)
	if left, _ := filepath.Glob(filepath.Join(a.thumbDir(), "*")); len(left) != 0 {
		t.Errorf("thumbs left: %v", left)
	}
}

// An existing pre-migration database must upgrade without losing rows.
func TestMigrateLegacy(t *testing.T) {
	dir := t.TempDir()
	db, _ := sql.Open("sqlite", filepath.Join(dir, "library.db"))
	db.Exec(`CREATE TABLE works (id INTEGER PRIMARY KEY AUTOINCREMENT, product_id TEXT, title TEXT NOT NULL,
		maker TEXT, work_type TEXT, age TEXT, genres TEXT DEFAULT '[]', release_date TEXT, description TEXT,
		cover TEXT, source_file TEXT, size INTEGER DEFAULT 0, meta_fetched INTEGER DEFAULT 0, added_at TEXT NOT NULL)`)
	db.Exec(`INSERT INTO works (title, added_at) VALUES ('old', '2025-01-01')`)
	db.Close()
	db, err := openDB(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{db: db}
	w, err := a.getWork(1)
	if err != nil || w.Title != "old" || w.Favorite {
		t.Fatalf("legacy row: %v %v", w, err)
	}
	db.Close()
	if db, err = openDB(dir); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	var v int
	db.QueryRow("PRAGMA user_version").Scan(&v)
	if v != len(migrations) {
		t.Errorf("user_version %d", v)
	}
}
