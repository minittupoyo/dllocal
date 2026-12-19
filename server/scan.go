package main

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
)

type scanItem struct {
	Name     string  `json:"name"`
	Status   string  `json:"status"` // pending | processing | done | error
	Progress float64 `json:"progress"`
	Message  string  `json:"message,omitempty"`
}

type scanJob struct {
	mu      sync.Mutex
	running bool
	items   []*scanItem
}

type scanSnapshot struct {
	Running bool       `json:"running"`
	Items   []scanItem `json:"items"`
}

func (j *scanJob) snapshot() scanSnapshot {
	j.mu.Lock()
	defer j.mu.Unlock()
	s := scanSnapshot{Running: j.running, Items: []scanItem{}}
	for _, it := range j.items {
		s.Items = append(s.Items, *it)
	}
	return s
}

func (j *scanJob) update(it *scanItem, fn func(*scanItem)) {
	j.mu.Lock()
	defer j.mu.Unlock()
	fn(it)
}

// volumeRe matches continuation volumes (.part2.rar etc.), which are read via the first volume.
var volumeRe = regexp.MustCompile(`(?i)\.part0*(?:[2-9]|\d{2,})\.rar$`)

// startScan imports archives from the inbox in the background; poll GET /api/scan for progress.
func (a *App) startScan(w http.ResponseWriter, r *http.Request) {
	j := &a.scan
	j.mu.Lock()
	if !j.running {
		var files []string
		for _, ext := range []string{"zip", "rar", "exe"} {
			m, _ := filepath.Glob(filepath.Join(a.inbox, "*."+ext))
			for _, f := range m {
				if !volumeRe.MatchString(f) {
					files = append(files, f)
				}
			}
		}
		sort.Strings(files)
		j.items = nil
		for _, f := range files {
			j.items = append(j.items, &scanItem{Name: filepath.Base(f), Status: "pending"})
		}
		if len(files) > 0 {
			j.running = true
			go a.runScan(files, j.items)
		}
	}
	j.mu.Unlock()
	writeJSON(w, 200, j.snapshot())
}

func (a *App) scanStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, a.scan.snapshot())
}

func (a *App) runScan(files []string, items []*scanItem) {
	j := &a.scan
	for i, f := range files {
		it := items[i]
		j.update(it, func(it *scanItem) { it.Status = "processing"; it.Message = "展開中" })
		report := func(p float64, msg string) {
			j.update(it, func(it *scanItem) { it.Progress, it.Message = p, msg })
		}
		work, sources, err := a.importArchive(f, it.Name, report)
		if err != nil {
			msg := err.Error()
			j.update(it, func(it *scanItem) { it.Status, it.Message = "error", msg })
			continue
		}
		for _, s := range append(sources, f) {
			os.Remove(s)
		}
		msg := work.Title
		if work.MetaFetched == 0 {
			msg = "メタデータ未取得(作品IDを設定してください)"
		}
		j.update(it, func(it *scanItem) { it.Status, it.Progress, it.Message = "done", 1, msg })
	}
	j.mu.Lock()
	j.running = false
	j.mu.Unlock()
}
