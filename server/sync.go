package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Deletions older than this are forgotten; clients syncing from before it get a full snapshot.
const tombstoneRetention = 90 * 24 * time.Hour

// syncMargin rewinds server_time so writes committing during a sync are not skipped next time.
var syncMargin = 2 * time.Second

type deletedProgress struct {
	WorkID int64  `json:"work_id"`
	Path   string `json:"path"`
}

type syncResponse struct {
	ServerTime  string          `json:"server_time"`
	Full        bool            `json:"full"`
	Works       []Work          `json:"works"`
	Progress    []progressEntry `json:"progress"`
	Collections []Collection    `json:"collections"`
	Deleted     struct {
		Works       []int64           `json:"works"`
		Collections []int64           `json:"collections"`
		Progress    []deletedProgress `json:"progress"`
	} `json:"deleted"`
}

// syncH returns everything changed at or after ?since=; pass back server_time next time.
func (a *App) syncH(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	horizon := now.Add(-tombstoneRetention).Format(tsLayout)
	a.db.Exec("DELETE FROM tombstones WHERE deleted_at < ?", horizon)

	since := ""
	if v := r.URL.Query().Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			fail(w, http.StatusUnprocessableEntity, "invalid since")
			return
		}
		since = t.UTC().Format(tsLayout)
	}
	resp := syncResponse{ServerTime: now.Add(-syncMargin).Format(tsLayout), Full: since == "" || since < horizon}
	if resp.Full {
		since = ""
	}
	resp.Works, resp.Progress, resp.Collections = []Work{}, []progressEntry{}, []Collection{}
	resp.Deleted.Works, resp.Deleted.Collections, resp.Deleted.Progress = []int64{}, []int64{}, []deletedProgress{}

	err := a.inTx(func(tx *sql.Tx) error {
		rows, err := tx.Query("SELECT "+cols+" FROM works WHERE updated_at >= ? ORDER BY id", since)
		if err != nil {
			return err
		}
		for rows.Next() {
			wk, err := scanWork(rows)
			if err != nil {
				rows.Close()
				return err
			}
			resp.Works = append(resp.Works, wk)
		}
		rows.Close()

		rows, err = tx.Query("SELECT "+progressCols+" FROM progress WHERE synced_at >= ?", since)
		if err != nil {
			return err
		}
		for rows.Next() {
			p, err := scanProgress(rows)
			if err != nil {
				rows.Close()
				return err
			}
			resp.Progress = append(resp.Progress, p)
		}
		rows.Close()

		rows, err = tx.Query(collectionSelect+" WHERE c.updated_at >= ? ORDER BY c.id", since)
		if err != nil {
			return err
		}
		for rows.Next() {
			c, err := scanCollection(rows)
			if err != nil {
				rows.Close()
				return err
			}
			resp.Collections = append(resp.Collections, c)
		}
		rows.Close()
		for i := range resp.Collections {
			c := &resp.Collections[i]
			c.WorkIDs = []int64{}
			rows, err := tx.Query("SELECT work_id FROM collection_items WHERE collection_id=? ORDER BY position", c.ID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var id int64
				rows.Scan(&id)
				c.WorkIDs = append(c.WorkIDs, id)
			}
			rows.Close()
		}

		if resp.Full {
			return nil
		}
		rows, err = tx.Query("SELECT kind, key FROM tombstones WHERE deleted_at >= ?", since)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var kind, key string
			rows.Scan(&kind, &key)
			switch kind {
			case "work", "collection":
				id, _ := strconv.ParseInt(key, 10, 64)
				if kind == "work" {
					resp.Deleted.Works = append(resp.Deleted.Works, id)
				} else {
					resp.Deleted.Collections = append(resp.Deleted.Collections, id)
				}
			case "progress":
				wid, path, _ := strings.Cut(key, ":")
				id, _ := strconv.ParseInt(wid, 10, 64)
				resp.Deleted.Progress = append(resp.Deleted.Progress, deletedProgress{id, path})
			}
		}
		return rows.Err()
	})
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, resp)
}
