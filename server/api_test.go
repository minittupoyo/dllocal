package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	db, err := openDB(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{data: dir, lib: filepath.Join(dir, "library"), db: db, password: "pw", proxies: parseProxies("")}
	a.key, _ = a.sessionKey()
	return a
}

func do(t *testing.T, h http.Handler, method, url, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, url, &buf)
	req.RemoteAddr = "192.168.1.5:1234"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAppAPI(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()

	if rec := do(t, h, "GET", "/api/works", "", nil); rec.Code != 401 {
		t.Fatalf("unauthenticated: %d", rec.Code)
	}
	rec := do(t, h, "POST", "/api/login", "", map[string]any{"password": "pw", "issue_token": true})
	var login struct{ Token string }
	json.Unmarshal(rec.Body.Bytes(), &login)
	if login.Token == "" {
		t.Fatalf("no token: %s", rec.Body)
	}
	if rec := do(t, h, "GET", "/api/works", "bad", nil); rec.Code != 401 {
		t.Fatalf("bad token: %d", rec.Code)
	}

	for i, title := range []string{"Alpha", "Beta 100%", "Gamma"} {
		genres, _ := json.Marshal([]string{"ASMR", "g" + itoa(int64(i))})
		creators, _ := json.Marshal(map[string][]string{"声優": {"山田花子"}})
		a.db.Exec(`INSERT INTO works (title, maker, work_type, genres, creators, added_at) VALUES (?,?,?,?,?,?)`,
			title, "maker"+itoa(int64(i%2)), "SOU", string(genres), string(creators), "2026-01-0"+itoa(int64(i+1)))
	}
	rec = do(t, h, "GET", "/api/works?limit=2&sort=title", login.Token, nil)
	var works []Work
	json.Unmarshal(rec.Body.Bytes(), &works)
	if len(works) != 2 || rec.Header().Get("X-Total-Count") != "3" || works[0].Title != "Alpha" {
		t.Fatalf("paging: %v total=%s", works, rec.Header().Get("X-Total-Count"))
	}
	for q, want := range map[string]string{"maker=maker0": "2", "genre=g1": "1", "creator=山田花子": "3", "q=100%25": "1", "age=R18": "0"} {
		rec = do(t, h, "GET", "/api/works?"+q, login.Token, nil)
		if got := rec.Header().Get("X-Total-Count"); got != want {
			t.Errorf("%s: total %s, want %s", q, got, want)
		}
	}

	base := filepath.Join(a.lib, "w1")
	os.MkdirAll(filepath.Join(base, "mp3"), 0o755)
	for _, f := range []string{"mp3/10 b.mp3", "mp3/2 a.mp3", "mp3/2 a.lrc", "mp3/cover.jpg"} {
		os.WriteFile(filepath.Join(base, f), []byte("x"), 0o644)
	}
	rec = do(t, h, "GET", "/api/works/1/tracks", login.Token, nil)
	var tracks []track
	json.Unmarshal(rec.Body.Bytes(), &tracks)
	if len(tracks) != 2 || tracks[0].Name != "2 a.mp3" || tracks[0].Subtitle == nil || tracks[0].URL != "/library/w1/mp3/2%20a.mp3" {
		t.Fatalf("tracks: %s", rec.Body)
	}
	if rec := do(t, h, "GET", tracks[0].URL, login.Token, nil); rec.Code != 200 {
		t.Fatalf("bearer on /library: %d", rec.Code)
	}

	put := func(path string, pos float64, at string) *httptest.ResponseRecorder {
		return do(t, h, "PUT", "/api/works/1/progress", login.Token,
			map[string]any{"path": path, "position": pos, "duration": 100, "updated_at": at})
	}
	if rec := put("mp3/2 a.mp3", 10, "2026-01-01T00:00:10Z"); rec.Code != 200 {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	put("mp3/2 a.mp3", 5, "2026-01-01T00:00:05Z") // stale
	put("mp3/10 b.mp3", 3, "2026-01-01T00:00:20Z")
	if rec := put("../x", 1, ""); rec.Code != 422 {
		t.Errorf("traversal: %d", rec.Code)
	}
	if rec := put("mp3/none.mp3", 1, ""); rec.Code != 404 {
		t.Errorf("missing: %d", rec.Code)
	}
	rec = do(t, h, "GET", "/api/works/1/progress", login.Token, nil)
	var pr struct {
		Last   progressEntry
		Tracks []progressEntry
	}
	json.Unmarshal(rec.Body.Bytes(), &pr)
	if pr.Last.Path != "mp3/10 b.mp3" || len(pr.Tracks) != 2 {
		t.Fatalf("progress: %s", rec.Body)
	}
	for _, p := range pr.Tracks {
		if p.Path == "mp3/2 a.mp3" && p.Position != 10 {
			t.Errorf("stale overwrote: %v", p)
		}
	}
	rec = do(t, h, "GET", "/api/progress", login.Token, nil)
	var recent []progressEntry
	json.Unmarshal(rec.Body.Bytes(), &recent)
	if len(recent) != 1 || recent[0].WorkID != 1 || recent[0].Path != "mp3/10 b.mp3" {
		t.Fatalf("recent: %s", rec.Body)
	}
	do(t, h, "DELETE", "/api/works/1", login.Token, nil)
	var n int
	a.db.QueryRow("SELECT COUNT(*) FROM progress").Scan(&n)
	if n != 0 {
		t.Errorf("progress left after delete: %d", n)
	}
}

func TestClientIP(t *testing.T) {
	a := &App{proxies: parseProxies("")}
	for _, c := range []struct{ remote, xff, want string }{
		{"203.0.113.9:1", "1.1.1.1", "203.0.113.9"},
		{"172.18.0.2:1", "198.51.100.7", "198.51.100.7"},
		{"172.18.0.2:1", "6.6.6.6, 198.51.100.7", "198.51.100.7"},
		{"172.18.0.2:1", "", "172.18.0.2"},
		{"172.18.0.2:1", "junk", "172.18.0.2"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := a.clientIP(r); got != c.want {
			t.Errorf("%v: got %s", c, got)
		}
	}
}

func TestVersionAndRefresh(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	rec := do(t, h, "GET", "/api/version", "", nil)
	var v struct {
		Version      string
		APIVersion   int  `json:"api_version"`
		AuthRequired bool `json:"auth_required"`
	}
	json.Unmarshal(rec.Body.Bytes(), &v)
	if rec.Code != 200 || v.APIVersion != apiVersion || !v.AuthRequired || v.Version == "" {
		t.Fatalf("version: %d %s", rec.Code, rec.Body)
	}

	if rec := do(t, h, "POST", "/api/token/refresh", "", nil); rec.Code != 401 {
		t.Fatalf("refresh without auth: %d", rec.Code)
	}
	// An expired token must not be refreshable.
	exp := "1." + a.sign("1")
	if rec := do(t, h, "POST", "/api/token/refresh", exp, nil); rec.Code != 401 {
		t.Fatalf("refresh with expired token: %d", rec.Code)
	}
	rec = do(t, h, "POST", "/api/token/refresh", login(t, a), nil)
	var r struct {
		Token     string
		ExpiresIn int `json:"expires_in"`
	}
	json.Unmarshal(rec.Body.Bytes(), &r)
	if rec.Code != 200 || !a.validToken(r.Token) || r.ExpiresIn != sessionSeconds {
		t.Fatalf("refresh: %d %s", rec.Code, rec.Body)
	}
}
