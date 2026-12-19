package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const userAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/124 Safari/537.36"

var sites = []string{"maniax", "home", "girls", "bl", "soft", "pro", "books", "appx", "comic", "ecchi-eng"}
var ageLabels = map[int]string{1: "全年齢", 2: "R-15", 3: "R-18"}

type dlMeta struct {
	WorkName    string `json:"work_name"`
	MakerName   string `json:"maker_name"`
	WorkType    string `json:"work_type"`
	AgeCategory json.RawMessage `json:"age_category"`
	Genres      []struct {
		Name string `json:"name"`
	} `json:"genres"`
	RegistDate string          `json:"regist_date"`
	IntroS     string          `json:"intro_s"`
	ImageMain  json.RawMessage `json:"image_main"`
	Creaters   json.RawMessage `json:"creaters"`
}

func (a *App) get(url string, limit int64) ([]byte, error) {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", userAgent)
	res, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, limit))
}

func (a *App) fetchMeta(pid string) *dlMeta {
	for _, site := range sites {
		body, err := a.get(fmt.Sprintf("https://www.dlsite.com/%s/api/=/product.json?workno=%s&locale=ja_JP", site, pid), 4<<20)
		if err != nil {
			continue
		}
		var list []dlMeta
		if json.Unmarshal(body, &list) == nil && len(list) > 0 {
			return &list[0]
		}
	}
	return nil
}

func parseCreators(raw json.RawMessage) map[string][]string {
	out := map[string][]string{}
	var m map[string][]struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return out
	}
	for role, people := range m {
		var names []string
		for _, p := range people {
			if p.Name != "" {
				names = append(names, p.Name)
			}
		}
		if len(names) > 0 {
			out[role] = names
		}
	}
	return out
}

func asInt(raw json.RawMessage) int {
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		n, _ = strconv.Atoi(s)
	}
	return n
}

// applyMeta fetches DLsite metadata (and the cover) for a work. false means not found.
func (a *App) applyMeta(id int64, pid string) (bool, error) {
	m := a.fetchMeta(pid)
	if m == nil {
		return false, nil
	}
	var cover any
	var im struct {
		URL string `json:"url"`
	}
	json.Unmarshal(m.ImageMain, &im)
	if im.URL != "" {
		u := im.URL
		if strings.HasPrefix(u, "//") {
			u = "https:" + u
		}
		if img, err := a.get(u, 20<<20); err == nil {
			dir := filepath.Join(a.lib, "w"+itoa(id))
			if os.MkdirAll(dir, 0o755) == nil && os.WriteFile(filepath.Join(dir, ".cover.jpg"), img, 0o644) == nil {
				cover = ".cover.jpg"
			}
		}
	}
	genres := []string{}
	for _, g := range m.Genres {
		genres = append(genres, g.Name)
	}
	gj, _ := json.Marshal(genres)
	cj, _ := json.Marshal(parseCreators(m.Creaters))
	var age any
	if l, ok := ageLabels[asInt(m.AgeCategory)]; ok {
		age = l
	}
	rel := m.RegistDate
	if len(rel) > 10 {
		rel = rel[:10]
	}
	_, err := a.db.Exec(`UPDATE works SET product_id=?, title=COALESCE(NULLIF(?,''), title), maker=?, work_type=?, age=?,
		genres=?, release_date=?, description=?, creators=?, cover=COALESCE(?, cover), meta_fetched=1 WHERE id=?`,
		pid, m.WorkName, nullable(m.MakerName), nullable(normalizeWorkTypeOrEmpty(m.WorkType)), age, string(gj), rel,
		nullable(m.IntroS), string(cj), cover, id)
	return err == nil, err
}

func normalizeWorkTypeOrEmpty(code string) string {
	if code == "" {
		return ""
	}
	return normalizeWorkType(code)
}
