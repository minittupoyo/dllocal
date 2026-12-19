package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Work struct {
	ID          int64               `json:"id"`
	ProductID   *string             `json:"product_id"`
	Title       string              `json:"title"`
	Maker       *string             `json:"maker"`
	WorkType    *string             `json:"work_type"`
	Age         *string             `json:"age"`
	Genres      []string            `json:"genres"`
	Creators    map[string][]string `json:"creators"`
	ReleaseDate *string             `json:"release_date"`
	Description *string             `json:"description"`
	Cover       *string             `json:"cover"`
	SourceFile  *string             `json:"source_file"`
	Size        int64               `json:"size"`
	MetaFetched int64               `json:"meta_fetched"`
	AddedAt     string              `json:"added_at"`
	CoverURL    *string             `json:"cover_url"`
}

const cols = "id, product_id, title, maker, work_type, age, genres, creators, release_date, description, cover, source_file, size, meta_fetched, added_at"

func openDB(dataDir string) (*sql.DB, error) {
	dsn := "file:" + filepath.ToSlash(filepath.Join(dataDir, "library.db")) + "?" + url.Values{
		"_pragma": {"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(NORMAL)"},
	}.Encode()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS works (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		product_id TEXT, title TEXT NOT NULL, maker TEXT, work_type TEXT,
		age TEXT, genres TEXT DEFAULT '[]', release_date TEXT, description TEXT,
		cover TEXT, source_file TEXT, size INTEGER DEFAULT 0,
		meta_fetched INTEGER DEFAULT 0, added_at TEXT NOT NULL)`)
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS progress (
		work_id INTEGER NOT NULL, path TEXT NOT NULL, position REAL NOT NULL,
		duration REAL, updated_at TEXT NOT NULL, PRIMARY KEY (work_id, path))`)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query("PRAGMA table_info(works)")
	if err != nil {
		return nil, err
	}
	hasCreators := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk)
		hasCreators = hasCreators || name == "creators"
	}
	rows.Close()
	if !hasCreators {
		if _, err := db.Exec("ALTER TABLE works ADD COLUMN creators TEXT"); err != nil {
			return nil, err
		}
	}
	return db, nil
}

func ptr(n sql.NullString) *string {
	if !n.Valid {
		return nil
	}
	return &n.String
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

type scanner interface{ Scan(...any) error }

func scanWork(s scanner) (Work, error) {
	var w Work
	var pid, maker, wt, age, genres, creators, rel, desc, cover, src sql.NullString
	var size, mf sql.NullInt64
	if err := s.Scan(&w.ID, &pid, &w.Title, &maker, &wt, &age, &genres, &creators, &rel, &desc, &cover, &src, &size, &mf, &w.AddedAt); err != nil {
		return w, err
	}
	w.ProductID, w.Maker, w.WorkType, w.Age = ptr(pid), ptr(maker), ptr(wt), ptr(age)
	w.ReleaseDate, w.Description, w.Cover, w.SourceFile = ptr(rel), ptr(desc), ptr(cover), ptr(src)
	w.Size, w.MetaFetched = size.Int64, mf.Int64
	json.Unmarshal([]byte(genres.String), &w.Genres)
	json.Unmarshal([]byte(creators.String), &w.Creators)
	if w.Genres == nil {
		w.Genres = []string{}
	}
	if w.Creators == nil {
		w.Creators = map[string][]string{}
	}
	if w.Cover != nil {
		u := "/library/w" + itoa(w.ID) + "/.cover.jpg"
		w.CoverURL = &u
	}
	return w, nil
}

func (a *App) getWork(id int64) (Work, error) {
	return scanWork(a.db.QueryRow("SELECT "+cols+" FROM works WHERE id=?", id))
}

type listQuery struct {
	Search, Sort, Maker, Genre, Creator, WorkType, Age string
	Limit, Offset                                      int
	Brief                                              bool
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func likePat(s string) string { return "%" + likeEscaper.Replace(s) + "%" }

// jsonLikePat matches s as a whole element of a JSON-encoded column.
func jsonLikePat(s string) string {
	b, _ := json.Marshal(s)
	return likePat(string(b))
}

func (a *App) listWorks(q listQuery) ([]Work, int, error) {
	order := map[string]string{
		"added":   "added_at DESC",
		"title":   "title COLLATE NOCASE",
		"maker":   "maker COLLATE NOCASE, title",
		"release": "release_date DESC",
	}[q.Sort]
	if order == "" {
		order = "added_at DESC"
	}
	var conds []string
	var args []any
	if q.Search != "" {
		conds = append(conds, `(title LIKE ? ESCAPE '\' OR maker LIKE ? ESCAPE '\' OR product_id LIKE ? ESCAPE '\'
			OR genres LIKE ? ESCAPE '\' OR creators LIKE ? ESCAPE '\')`)
		p := likePat(q.Search)
		args = append(args, p, p, p, p, p)
	}
	for _, f := range []struct{ col, v string }{
		{"maker", q.Maker}, {"work_type", q.WorkType}, {"age", q.Age},
	} {
		if f.v != "" {
			conds = append(conds, f.col+" = ?")
			args = append(args, f.v)
		}
	}
	if q.Genre != "" {
		conds = append(conds, `genres LIKE ? ESCAPE '\'`)
		args = append(args, jsonLikePat(q.Genre))
	}
	if q.Creator != "" {
		conds = append(conds, `creators LIKE ? ESCAPE '\'`)
		args = append(args, jsonLikePat(q.Creator))
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	var total int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM works"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	sqlStr := "SELECT " + cols + " FROM works" + where + " ORDER BY " + order + ", id DESC"
	if q.Limit > 0 {
		sqlStr += " LIMIT ? OFFSET ?"
		args = append(args, q.Limit, q.Offset)
	}
	rows, err := a.db.Query(sqlStr, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	works := []Work{}
	for rows.Next() {
		w, err := scanWork(rows)
		if err != nil {
			return nil, 0, err
		}
		if q.Brief {
			w.Description = nil
		}
		works = append(works, w)
	}
	return works, total, rows.Err()
}

// backfillCreators fills creators for works fetched before that column existed.
func (a *App) backfillCreators() {
	rows, err := a.db.Query("SELECT id, product_id FROM works WHERE meta_fetched=1 AND creators IS NULL AND product_id IS NOT NULL")
	if err != nil {
		return
	}
	type job struct {
		id  int64
		pid string
	}
	var jobs []job
	for rows.Next() {
		var j job
		rows.Scan(&j.id, &j.pid)
		jobs = append(jobs, j)
	}
	rows.Close()
	for _, j := range jobs {
		if _, err := a.applyMeta(j.id, j.pid); err != nil {
			log.Printf("backfill failed: %s: %v", j.pid, err)
		}
		time.Sleep(time.Second)
	}
}
