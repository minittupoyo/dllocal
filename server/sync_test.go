package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestSync(t *testing.T) {
	syncMargin = 0
	a := newTestApp(t)
	h, tok := a.routes(), login(t, a)
	w1 := addWork(t, a, "A", nil, nil)
	w2 := addWork(t, a, "B", nil, nil)
	w3 := addWork(t, a, "C", nil, nil)
	os.MkdirAll(filepath.Join(a.lib, "w"+itoa(w2)), 0o755)
	os.WriteFile(filepath.Join(a.lib, "w"+itoa(w2), "t.mp3"), []byte("x"), 0o644)
	do(t, h, "PUT", "/api/works/"+itoa(w2)+"/progress", tok, map[string]any{"path": "t.mp3", "position": 1})
	rec := do(t, h, "POST", "/api/collections", tok, map[string]any{"name": "c"})
	var c Collection
	json.Unmarshal(rec.Body.Bytes(), &c)

	sync := func(since string) syncResponse {
		t.Helper()
		rec := do(t, h, "GET", "/api/sync?since="+since, tok, nil)
		if rec.Code != 200 {
			t.Fatalf("sync: %d %s", rec.Code, rec.Body)
		}
		var s syncResponse
		json.Unmarshal(rec.Body.Bytes(), &s)
		return s
	}
	time.Sleep(5 * time.Millisecond)
	full := sync("")
	if !full.Full || len(full.Works) != 3 || len(full.Progress) != 1 || len(full.Collections) != 1 {
		t.Fatalf("full: %+v", full)
	}
	time.Sleep(5 * time.Millisecond)

	if s := sync(full.ServerTime); s.Full || len(s.Works)+len(s.Progress)+len(s.Collections) != 0 {
		t.Fatalf("no changes: %+v", s)
	}
	// A client syncing from older than the retention window is told to start over.
	if s := sync("2000-01-01T00:00:00Z"); !s.Full {
		t.Error("stale since should be full")
	}

	do(t, h, "PUT", "/api/works/"+itoa(w1)+"/state", tok, map[string]any{"favorite": true})
	do(t, h, "POST", "/api/collections/"+itoa(c.ID)+"/works", tok, map[string]any{"work_id": w3})
	do(t, h, "DELETE", "/api/works/"+itoa(w2), tok, nil)
	time.Sleep(5 * time.Millisecond)
	s := sync(full.ServerTime)
	ids := []int64{}
	for _, wk := range s.Works {
		ids = append(ids, wk.ID)
	}
	if !slices.Equal(ids, []int64{w1}) || !s.Works[0].Favorite {
		t.Errorf("changed works: %v", ids)
	}
	if !slices.Equal(s.Deleted.Works, []int64{w2}) {
		t.Errorf("deleted works: %v", s.Deleted.Works)
	}
	if len(s.Deleted.Progress) != 1 || s.Deleted.Progress[0] != (deletedProgress{w2, "t.mp3"}) {
		t.Errorf("deleted progress: %v", s.Deleted.Progress)
	}
	if len(s.Collections) != 1 || !slices.Equal(s.Collections[0].WorkIDs, []int64{w3}) {
		t.Errorf("collections: %+v", s.Collections)
	}

	time.Sleep(5 * time.Millisecond)
	next := s.ServerTime
	do(t, h, "DELETE", "/api/collections/"+itoa(c.ID), tok, nil)
	if s := sync(next); !slices.Equal(s.Deleted.Collections, []int64{c.ID}) || len(s.Works) != 0 {
		t.Errorf("deleted collection: %+v", s)
	}
	if rec := do(t, h, "GET", "/api/sync?since=garbage", tok, nil); rec.Code != 422 {
		t.Errorf("bad since: %d", rec.Code)
	}
}
