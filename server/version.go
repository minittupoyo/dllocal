package main

import (
	"net/http"
	"runtime/debug"
)

// apiVersion is bumped on breaking API changes.
const apiVersion = 1

// version is set with -ldflags "-X main.version=..."; otherwise the VCS revision is used.
var version = "dev"

func buildVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return "dev-" + s.Value[:7]
			}
		}
	}
	return version
}

func (a *App) versionH(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"version":       buildVersion(),
		"api_version":   apiVersion,
		"auth_required": a.password != "",
	})
}
