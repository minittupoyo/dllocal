package main

import (
	"encoding/json"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var audioExts = map[string]bool{".mp3": true, ".wav": true, ".flac": true, ".m4a": true, ".aac": true, ".ogg": true, ".opus": true}
var subtitleExts = []string{".lrc", ".vtt", ".srt", ".txt"}

type fileRef struct {
	Path string `json:"path"`
	URL  string `json:"url"`
}

type track struct {
	Path     string   `json:"path"`
	Dir      string   `json:"dir"`
	Name     string   `json:"name"`
	Size     int64    `json:"size"`
	MIME     string   `json:"mime"`
	URL      string   `json:"url"`
	Duration *float64 `json:"duration"`
	Subtitle *fileRef `json:"subtitle"`
}

func libraryURL(workID int64, rel string) string {
	parts := strings.Split(rel, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return "/library/w" + itoa(workID) + "/" + strings.Join(parts, "/")
}

// naturalLess compares strings case-insensitively with digit runs as numbers.
func naturalLess(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	for a != "" && b != "" {
		da, db := unicode.IsDigit(rune(a[0])), unicode.IsDigit(rune(b[0]))
		if da && db {
			na, ra := splitDigits(a)
			nb, rb := splitDigits(b)
			na, nb = strings.TrimLeft(na, "0"), strings.TrimLeft(nb, "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			a, b = ra, rb
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func splitDigits(s string) (digits, rest string) {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i], s[i:]
}

// findSubtitle returns the subtitle for an audio file, named like track01.vtt or track01.wav.vtt.
func findSubtitle(files map[string]int64, audio string) string {
	ext := path.Ext(audio)
	stem := strings.TrimSuffix(audio, ext)
	bases := []string{stem, audio}
	if strings.EqualFold(ext, ".flac") {
		// Converted files keep the subtitles named after the original WAV.
		bases = append(bases, stem+".wav", stem+".WAV")
	}
	for _, se := range subtitleExts {
		for _, b := range bases {
			for _, cand := range []string{b + se, b + strings.ToUpper(se)} {
				if _, ok := files[cand]; ok {
					return cand
				}
			}
		}
	}
	return ""
}

func (a *App) tracksH(w http.ResponseWriter, r *http.Request, work Work) {
	files := a.workFiles(work.ID)
	sizes := make(map[string]int64, len(files))
	for _, f := range files {
		sizes[f.Path] = f.Size
	}
	tracks := []track{}
	for _, f := range files {
		ext := strings.ToLower(path.Ext(f.Path))
		if !audioExts[ext] {
			continue
		}
		t := track{
			Path: f.Path, Dir: path.Dir(f.Path), Name: path.Base(f.Path), Size: f.Size,
			MIME: mime.TypeByExtension(ext), URL: libraryURL(work.ID, f.Path),
		}
		if t.Dir == "." {
			t.Dir = ""
		}
		if sub := findSubtitle(sizes, f.Path); sub != "" {
			t.Subtitle = &fileRef{Path: sub, URL: libraryURL(work.ID, sub)}
		}
		tracks = append(tracks, t)
	}
	durs := a.durations(work.ID, files)
	for i := range tracks {
		tracks[i].Duration = durs[tracks[i].Path]
	}
	sort.SliceStable(tracks, func(i, j int) bool {
		if tracks[i].Dir != tracks[j].Dir {
			return naturalLess(tracks[i].Dir, tracks[j].Dir)
		}
		return naturalLess(tracks[i].Name, tracks[j].Name)
	})
	writeJSON(w, 200, tracks)
}

type progressEntry struct {
	WorkID    int64    `json:"work_id,omitempty"`
	Path      string   `json:"path"`
	Position  float64  `json:"position"`
	Duration  *float64 `json:"duration"`
	UpdatedAt string   `json:"updated_at"`
}

const tsLayout = "2006-01-02T15:04:05.000Z"

func scanProgress(s scanner) (progressEntry, error) {
	var p progressEntry
	var dur *float64
	err := s.Scan(&p.WorkID, &p.Path, &p.Position, &dur, &p.UpdatedAt)
	p.Duration = dur
	return p, err
}

const progressCols = "work_id, path, position, duration, updated_at"

func (a *App) getProgressH(w http.ResponseWriter, r *http.Request, work Work) {
	rows, err := a.db.Query("SELECT "+progressCols+" FROM progress WHERE work_id=? ORDER BY updated_at DESC", work.ID)
	if err != nil {
		failErr(w, err)
		return
	}
	defer rows.Close()
	tracks := []progressEntry{}
	for rows.Next() {
		p, err := scanProgress(rows)
		if err != nil {
			failErr(w, err)
			return
		}
		p.WorkID = 0
		tracks = append(tracks, p)
	}
	var last *progressEntry
	if len(tracks) > 0 {
		last = &tracks[0]
	}
	writeJSON(w, 200, map[string]any{"last": last, "tracks": tracks})
}

func (a *App) putProgressH(w http.ResponseWriter, r *http.Request, work Work) {
	var body struct {
		Path      string   `json:"path"`
		Position  float64  `json:"position"`
		Duration  *float64 `json:"duration"`
		UpdatedAt string   `json:"updated_at"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil || body.Position < 0 {
		fail(w, http.StatusUnprocessableEntity, "invalid body")
		return
	}
	rel := path.Clean(body.Path)
	if body.Path == "" || strings.HasPrefix(rel, "/") || rel == ".." || strings.HasPrefix(rel, "../") {
		fail(w, http.StatusUnprocessableEntity, "invalid path")
		return
	}
	full := filepath.Join(a.lib, "w"+itoa(work.ID), filepath.FromSlash(rel))
	if info, err := os.Stat(full); err != nil || !info.Mode().IsRegular() {
		fail(w, http.StatusNotFound, "ファイルが見つかりません")
		return
	}
	now := time.Now().UTC()
	at := now
	if body.UpdatedAt != "" {
		t, err := time.Parse(time.RFC3339Nano, body.UpdatedAt)
		if err != nil {
			fail(w, http.StatusUnprocessableEntity, "invalid updated_at")
			return
		}
		at = t.UTC()
		if at.After(now.Add(time.Minute)) {
			at = now
		}
	}
	// A newer stored entry wins, so stale offline syncs don't overwrite it.
	_, err := a.db.Exec(`INSERT INTO progress (work_id, path, position, duration, updated_at) VALUES (?,?,?,?,?)
		ON CONFLICT(work_id, path) DO UPDATE SET position=excluded.position,
		duration=COALESCE(excluded.duration, progress.duration), updated_at=excluded.updated_at
		WHERE excluded.updated_at > progress.updated_at`,
		work.ID, rel, body.Position, body.Duration, at.Format(tsLayout))
	if err != nil {
		failErr(w, err)
		return
	}
	p, err := scanProgress(a.db.QueryRow("SELECT "+progressCols+" FROM progress WHERE work_id=? AND path=?", work.ID, rel))
	if err != nil {
		failErr(w, err)
		return
	}
	p.WorkID = 0
	writeJSON(w, 200, p)
}

func (a *App) deleteProgressH(w http.ResponseWriter, r *http.Request, work Work) {
	if p := r.URL.Query().Get("path"); p != "" {
		a.db.Exec("DELETE FROM progress WHERE work_id=? AND path=?", work.ID, p)
	} else {
		a.db.Exec("DELETE FROM progress WHERE work_id=?", work.ID)
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// recentProgressH lists the latest played track per work, newest first.
func (a *App) recentProgressH(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := a.db.Query(`SELECT `+progressCols+` FROM progress p
		WHERE updated_at = (SELECT MAX(updated_at) FROM progress WHERE work_id = p.work_id)
		GROUP BY work_id ORDER BY updated_at DESC LIMIT ?`, limit)
	if err != nil {
		failErr(w, err)
		return
	}
	defer rows.Close()
	out := []progressEntry{}
	for rows.Next() {
		p, err := scanProgress(rows)
		if err != nil {
			failErr(w, err)
			return
		}
		out = append(out, p)
	}
	writeJSON(w, 200, out)
}
