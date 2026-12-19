package main

import (
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The spec must document exactly the /api routes registered in routes().
func TestOpenAPICoversRoutes(t *testing.T) {
	src, err := os.ReadFile("handlers.go")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal(openapiSpec, &spec); err != nil {
		t.Fatal(err)
	}
	documented := map[string]bool{}
	for p, ops := range spec.Paths {
		for m := range ops {
			documented[strings.ToUpper(m)+" "+p] = true
		}
	}
	var missing []string
	for _, m := range regexp.MustCompile(`"(GET|POST|PUT|PATCH|DELETE) (/api/[^"]+)"`).FindAllStringSubmatch(string(src), -1) {
		p := m[2]
		if strings.Contains(p, "{cid}") {
			p = strings.ReplaceAll(strings.ReplaceAll(p, "{id}", "{work_id}"), "{cid}", "{id}")
		}
		key := m[1] + " " + p
		if !documented[key] {
			missing = append(missing, key)
		}
		delete(documented, key)
	}
	for k := range documented {
		if strings.Contains(k, " /api/") {
			missing = append(missing, "not registered: "+k)
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Error(m)
	}
}
