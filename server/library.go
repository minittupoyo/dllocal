package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

var workStatuses = map[string]bool{"": true, "listening": true, "finished": true, "on_hold": true}

func (a *App) putStateH(w http.ResponseWriter, r *http.Request, work Work) {
	var body struct {
		Favorite *bool   `json:"favorite"`
		Rating   *int    `json:"rating"`
		Status   *string `json:"status"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil ||
		(body.Rating != nil && (*body.Rating < 0 || *body.Rating > 5)) ||
		(body.Status != nil && !workStatuses[*body.Status]) {
		fail(w, http.StatusUnprocessableEntity, "invalid body")
		return
	}
	if body.Favorite != nil {
		a.db.Exec("UPDATE works SET favorite=? WHERE id=?", *body.Favorite, work.ID)
	}
	if body.Rating != nil {
		a.db.Exec("UPDATE works SET rating=? WHERE id=?", *body.Rating, work.ID)
	}
	if body.Status != nil {
		a.db.Exec("UPDATE works SET status=? WHERE id=?", nullable(*body.Status), work.ID)
	}
	updated, err := a.getWork(work.ID)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, updated)
}

type facet struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func sortedFacets(m map[string]int) []facet {
	out := make([]facet, 0, len(m))
	for k, v := range m {
		out = append(out, facet{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (a *App) facetsH(w http.ResponseWriter, r *http.Request) {
	works, _, err := a.listWorks(listQuery{})
	if err != nil {
		failErr(w, err)
		return
	}
	makers, genres, types, ages := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	creators := map[string]map[string]int{}
	inc := func(m map[string]int, v *string) {
		if v != nil && *v != "" {
			m[*v]++
		}
	}
	for _, wk := range works {
		inc(makers, wk.Maker)
		inc(types, wk.WorkType)
		inc(ages, wk.Age)
		for _, g := range wk.Genres {
			genres[g]++
		}
		for role, names := range wk.Creators {
			if creators[role] == nil {
				creators[role] = map[string]int{}
			}
			for _, n := range names {
				creators[role][n]++
			}
		}
	}
	cf := map[string][]facet{}
	for role, m := range creators {
		cf[role] = sortedFacets(m)
	}
	writeJSON(w, 200, map[string]any{
		"total": len(works), "makers": sortedFacets(makers), "genres": sortedFacets(genres),
		"work_types": sortedFacets(types), "ages": sortedFacets(ages), "creators": cf,
	})
}

// --- collections ---

type Collection struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Count     int     `json:"count"`
	CoverURL  *string `json:"cover_url"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
	Works     []Work  `json:"works,omitempty"`
	WorkIDs   []int64 `json:"work_ids,omitempty"`
}

const collectionSelect = `SELECT c.id, c.name, c.created_at, c.updated_at,
	(SELECT COUNT(*) FROM collection_items WHERE collection_id = c.id),
	(SELECT w.id FROM collection_items i JOIN works w ON w.id = i.work_id
		WHERE i.collection_id = c.id AND w.cover IS NOT NULL ORDER BY i.position LIMIT 1)
	FROM collections c`

func scanCollection(s scanner) (Collection, error) {
	var c Collection
	var coverID sql.NullInt64
	if err := s.Scan(&c.ID, &c.Name, &c.CreatedAt, &c.UpdatedAt, &c.Count, &coverID); err != nil {
		return c, err
	}
	if coverID.Valid {
		u := "/library/w" + itoa(coverID.Int64) + "/.cover.jpg"
		c.CoverURL = &u
	}
	return c, nil
}

func nowTS() string { return time.Now().UTC().Format(tsLayout) }

func (a *App) withCollection(h func(http.ResponseWriter, *http.Request, Collection)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
		if err == nil {
			var c Collection
			if c, err = scanCollection(a.db.QueryRow(collectionSelect+" WHERE c.id=?", id)); err == nil {
				h(w, r, c)
				return
			}
		}
		fail(w, http.StatusNotFound, "Not Found")
	})
}

func (a *App) listCollectionsH(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(collectionSelect + " ORDER BY c.updated_at DESC")
	if err != nil {
		failErr(w, err)
		return
	}
	defer rows.Close()
	out := []Collection{}
	for rows.Next() {
		c, err := scanCollection(rows)
		if err != nil {
			failErr(w, err)
			return
		}
		out = append(out, c)
	}
	writeJSON(w, 200, out)
}

func decodeName(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body struct {
		Name string `json:"name"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil || strings.TrimSpace(body.Name) == "" {
		fail(w, http.StatusUnprocessableEntity, "名前を入力してください")
		return "", false
	}
	return strings.TrimSpace(body.Name), true
}

func (a *App) respondCollection(w http.ResponseWriter, id int64, code int) {
	c, err := scanCollection(a.db.QueryRow(collectionSelect+" WHERE c.id=?", id))
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, code, c)
}

func (a *App) createCollectionH(w http.ResponseWriter, r *http.Request) {
	name, ok := decodeName(w, r)
	if !ok {
		return
	}
	now := nowTS()
	res, err := a.db.Exec("INSERT INTO collections (name, created_at, updated_at) VALUES (?,?,?)", name, now, now)
	if err != nil {
		failErr(w, err)
		return
	}
	id, _ := res.LastInsertId()
	a.respondCollection(w, id, http.StatusCreated)
}

func (a *App) getCollectionH(w http.ResponseWriter, r *http.Request, c Collection) {
	rows, err := a.db.Query(`SELECT `+prefixed("w.", cols)+` FROM collection_items i JOIN works w ON w.id = i.work_id
		WHERE i.collection_id = ? ORDER BY i.position`, c.ID)
	if err != nil {
		failErr(w, err)
		return
	}
	defer rows.Close()
	c.Works = []Work{}
	for rows.Next() {
		wk, err := scanWork(rows)
		if err != nil {
			failErr(w, err)
			return
		}
		wk.Description = nil
		c.Works = append(c.Works, wk)
	}
	writeJSON(w, 200, c)
}

func prefixed(p, list string) string {
	parts := strings.Split(list, ", ")
	for i := range parts {
		parts[i] = p + parts[i]
	}
	return strings.Join(parts, ", ")
}

func (a *App) renameCollectionH(w http.ResponseWriter, r *http.Request, c Collection) {
	name, ok := decodeName(w, r)
	if !ok {
		return
	}
	a.db.Exec("UPDATE collections SET name=?, updated_at=? WHERE id=?", name, nowTS(), c.ID)
	a.respondCollection(w, c.ID, 200)
}

func (a *App) deleteCollectionH(w http.ResponseWriter, r *http.Request, c Collection) {
	a.db.Exec("DELETE FROM collection_items WHERE collection_id=?", c.ID)
	a.db.Exec("DELETE FROM collections WHERE id=?", c.ID)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

var errUnknownWork = &apiErr{Status: http.StatusUnprocessableEntity, Msg: "存在しない作品が含まれています"}

// setCollectionWorksH replaces the collection's works and their order.
func (a *App) setCollectionWorksH(w http.ResponseWriter, r *http.Request, c Collection) {
	var body struct {
		WorkIDs []int64 `json:"work_ids"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body) != nil {
		fail(w, http.StatusUnprocessableEntity, "invalid body")
		return
	}
	err := a.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM collection_items WHERE collection_id=?", c.ID); err != nil {
			return err
		}
		seen := map[int64]bool{}
		pos := 0
		for _, id := range body.WorkIDs {
			if seen[id] {
				continue
			}
			seen[id] = true
			if err := insertItem(tx, c.ID, id, pos); err != nil {
				return err
			}
			pos++
		}
		return touchCollection(tx, c.ID)
	})
	if err != nil {
		failErr(w, err)
		return
	}
	a.respondCollection(w, c.ID, 200)
}

func insertItem(tx *sql.Tx, cid, wid int64, pos int) error {
	var n int
	if err := tx.QueryRow("SELECT COUNT(*) FROM works WHERE id=?", wid).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return errUnknownWork
	}
	_, err := tx.Exec(`INSERT INTO collection_items (collection_id, work_id, position) VALUES (?,?,?)
		ON CONFLICT DO NOTHING`, cid, wid, pos)
	return err
}

func touchCollection(tx *sql.Tx, cid int64) error {
	_, err := tx.Exec("UPDATE collections SET updated_at=? WHERE id=?", nowTS(), cid)
	return err
}

func (a *App) inTx(f func(*sql.Tx) error) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (a *App) addCollectionWorkH(w http.ResponseWriter, r *http.Request, c Collection) {
	var body struct {
		WorkID int64 `json:"work_id"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil {
		fail(w, http.StatusUnprocessableEntity, "invalid body")
		return
	}
	err := a.inTx(func(tx *sql.Tx) error {
		var next int
		if err := tx.QueryRow("SELECT COALESCE(MAX(position)+1, 0) FROM collection_items WHERE collection_id=?", c.ID).Scan(&next); err != nil {
			return err
		}
		if err := insertItem(tx, c.ID, body.WorkID, next); err != nil {
			return err
		}
		return touchCollection(tx, c.ID)
	})
	if err != nil {
		failErr(w, err)
		return
	}
	a.respondCollection(w, c.ID, 200)
}

func (a *App) removeCollectionWorkH(w http.ResponseWriter, r *http.Request, c Collection) {
	wid, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, http.StatusNotFound, "Not Found")
		return
	}
	err = a.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM collection_items WHERE collection_id=? AND work_id=?", c.ID, wid); err != nil {
			return err
		}
		return touchCollection(tx, c.ID)
	})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		failErr(w, err)
		return
	}
	a.respondCollection(w, c.ID, 200)
}
