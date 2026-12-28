package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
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
	Favorite    bool                `json:"favorite"`
	Rating      int                 `json:"rating"`
	Status      *string             `json:"status"`
	UpdatedAt   string              `json:"updated_at"`
}

const cols = "id, product_id, title, maker, work_type, age, genres, creators, release_date, description, cover, source_file, size, meta_fetched, added_at, favorite, rating, status, updated_at"

func openDB(dataDir string) (*sql.DB, error) {
	dsn := "file:" + filepath.ToSlash(filepath.Join(dataDir, "library.db")) + "?" + url.Values{
		"_pragma": {"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(NORMAL)"},
	}.Encode()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	if err := migrate(db); err != nil {
		return nil, err
	}
	return db, nil
}

// migrations run in order; PRAGMA user_version records how many have been applied.
var migrations = []func(tx *sql.Tx) error{
	func(tx *sql.Tx) error {
		_, err := tx.Exec(`CREATE TABLE IF NOT EXISTS works (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			product_id TEXT, title TEXT NOT NULL, maker TEXT, work_type TEXT,
			age TEXT, genres TEXT DEFAULT '[]', release_date TEXT, description TEXT,
			cover TEXT, source_file TEXT, size INTEGER DEFAULT 0,
			meta_fetched INTEGER DEFAULT 0, added_at TEXT NOT NULL)`)
		if err == nil {
			err = addColumn(tx, "works", "creators", "TEXT")
		}
		if err == nil {
			_, err = tx.Exec(`CREATE TABLE IF NOT EXISTS progress (
				work_id INTEGER NOT NULL, path TEXT NOT NULL, position REAL NOT NULL,
				duration REAL, updated_at TEXT NOT NULL, PRIMARY KEY (work_id, path))`)
		}
		return err
	},
	func(tx *sql.Tx) error {
		for _, c := range [][2]string{
			{"favorite", "INTEGER NOT NULL DEFAULT 0"},
			{"rating", "INTEGER NOT NULL DEFAULT 0"},
			{"status", "TEXT"},
		} {
			if err := addColumn(tx, "works", c[0], c[1]); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`CREATE TABLE collections (
			id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
		CREATE TABLE collection_items (
			collection_id INTEGER NOT NULL, work_id INTEGER NOT NULL, position INTEGER NOT NULL,
			PRIMARY KEY (collection_id, work_id));
		CREATE INDEX collection_items_work ON collection_items(work_id)`)
		return err
	},
	func(tx *sql.Tx) error {
		// Triggers keep updated_at and tombstones current for every write path.
		_, err := tx.Exec(`ALTER TABLE works ADD COLUMN updated_at TEXT;
		UPDATE works SET updated_at = ` + sqlNow + `;
		ALTER TABLE progress ADD COLUMN synced_at TEXT;
		UPDATE progress SET synced_at = ` + sqlNow + `;
		CREATE TABLE tombstones (kind TEXT NOT NULL, key TEXT NOT NULL, deleted_at TEXT NOT NULL,
			PRIMARY KEY (kind, key));
		CREATE INDEX tombstones_deleted ON tombstones(deleted_at);
		CREATE INDEX works_updated ON works(updated_at);
		CREATE INDEX progress_synced ON progress(synced_at);
		CREATE TRIGGER works_ins AFTER INSERT ON works BEGIN
			UPDATE works SET updated_at = ` + sqlNow + ` WHERE id = NEW.id;
			DELETE FROM tombstones WHERE kind = 'work' AND key = CAST(NEW.id AS TEXT);
		END;
		CREATE TRIGGER works_upd AFTER UPDATE ON works WHEN NEW.updated_at IS OLD.updated_at BEGIN
			UPDATE works SET updated_at = ` + sqlNow + ` WHERE id = NEW.id;
		END;
		CREATE TRIGGER works_del AFTER DELETE ON works BEGIN
			INSERT OR REPLACE INTO tombstones VALUES ('work', OLD.id, ` + sqlNow + `);
		END;
		CREATE TRIGGER progress_ins AFTER INSERT ON progress BEGIN
			UPDATE progress SET synced_at = ` + sqlNow + ` WHERE work_id = NEW.work_id AND path = NEW.path;
			DELETE FROM tombstones WHERE kind = 'progress' AND key = NEW.work_id || ':' || NEW.path;
		END;
		CREATE TRIGGER progress_upd AFTER UPDATE ON progress WHEN NEW.synced_at IS OLD.synced_at BEGIN
			UPDATE progress SET synced_at = ` + sqlNow + ` WHERE work_id = NEW.work_id AND path = NEW.path;
		END;
		CREATE TRIGGER progress_del AFTER DELETE ON progress BEGIN
			INSERT OR REPLACE INTO tombstones VALUES ('progress', OLD.work_id || ':' || OLD.path, ` + sqlNow + `);
		END;
		CREATE TRIGGER collections_del AFTER DELETE ON collections BEGIN
			INSERT OR REPLACE INTO tombstones VALUES ('collection', OLD.id, ` + sqlNow + `);
		END;
		CREATE TRIGGER items_ins AFTER INSERT ON collection_items BEGIN
			UPDATE collections SET updated_at = ` + sqlNow + ` WHERE id = NEW.collection_id;
		END;
		CREATE TRIGGER items_del AFTER DELETE ON collection_items BEGIN
			UPDATE collections SET updated_at = ` + sqlNow + ` WHERE id = OLD.collection_id;
		END`)
		return err
	},
	func(tx *sql.Tx) error {
		_, err := tx.Exec(`CREATE TABLE track_meta (
			work_id INTEGER NOT NULL, path TEXT NOT NULL, size INTEGER NOT NULL, mtime INTEGER NOT NULL,
			duration REAL, PRIMARY KEY (work_id, path))`)
		return err
	},
	func(tx *sql.Tx) error {
		for label, t := range legacyWorkTypeLabels {
			if _, err := tx.Exec(`UPDATE works SET work_type = ? WHERE work_type = ?`, t, label); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`UPDATE works SET work_type = 'other' WHERE work_type IS NOT NULL AND work_type NOT IN
			('game','comic','illust','novel','movie','voice','music','tool','other')`)
		return err
	},
	func(tx *sql.Tx) error {
		// Verified WAV to FLAC conversions whose WAV has not been replaced yet.
		_, err := tx.Exec(`CREATE TABLE conversions (
			work_id INTEGER NOT NULL, src TEXT NOT NULL, dst TEXT NOT NULL, PRIMARY KEY (work_id, src))`)
		return err
	},
}

const sqlNow = `strftime('%Y-%m-%dT%H:%M:%fZ', 'now')`

func migrate(db *sql.DB) error {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	for i := version; i < len(migrations); i++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if err := migrations[i](tx); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func addColumn(tx *sql.Tx, table, col, def string) error {
	var n int
	if err := tx.QueryRow("SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?", table, col).Scan(&n); err != nil || n > 0 {
		return err
	}
	_, err := tx.Exec("ALTER TABLE " + table + " ADD COLUMN " + col + " " + def)
	return err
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
	var maker, wt, age, genres, creators, rel, desc, cover, src sql.NullString
	var pid, status, upd sql.NullString
	var size, mf sql.NullInt64
	if err := s.Scan(&w.ID, &pid, &w.Title, &maker, &wt, &age, &genres, &creators, &rel, &desc, &cover, &src, &size, &mf, &w.AddedAt,
		&w.Favorite, &w.Rating, &status, &upd); err != nil {
		return w, err
	}
	w.ProductID, w.Maker, w.WorkType, w.Age = ptr(pid), ptr(maker), ptr(wt), ptr(age)
	w.ReleaseDate, w.Description, w.Cover, w.SourceFile = ptr(rel), ptr(desc), ptr(cover), ptr(src)
	w.Size, w.MetaFetched, w.Status, w.UpdatedAt = size.Int64, mf.Int64, ptr(status), upd.String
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
	Search, Sort, Maker, Genre, Creator, WorkType, Age, Status string
	Limit, Offset, Collection                                  int
	Brief, Favorite                                            bool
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
		"rating":  "rating DESC, added_at DESC",
		"played":  "(SELECT MAX(updated_at) FROM progress WHERE work_id = works.id) DESC",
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
		{"maker", q.Maker}, {"work_type", q.WorkType}, {"age", q.Age}, {"status", q.Status},
	} {
		if f.v != "" {
			conds = append(conds, f.col+" = ?")
			args = append(args, f.v)
		}
	}
	if q.Favorite {
		conds = append(conds, "favorite = 1")
	}
	if q.Collection > 0 {
		conds = append(conds, "id IN (SELECT work_id FROM collection_items WHERE collection_id = ?)")
		args = append(args, q.Collection)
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
