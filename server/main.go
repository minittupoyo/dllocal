package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

type App struct {
	db       *sql.DB
	data     string
	lib      string
	inbox    string
	tmp      string
	static   string
	password string
	key      []byte
	client   *http.Client
	limiter  loginLimiter
	proxies  []*net.IPNet
	scan     scanJob
	conv     converter
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return n
	}
	return def
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	log.SetFlags(log.LstdFlags)

	data, _ := filepath.Abs(env("DATA_DIR", "./data"))
	a := &App{
		data:     data,
		lib:      filepath.Join(data, "library"),
		inbox:    filepath.Join(data, "inbox"),
		tmp:      filepath.Join(data, "tmp"),
		static:   env("STATIC_DIR", "../web/dist"),
		password: os.Getenv("DLLOCAL_PASSWORD"),
		proxies:  parseProxies(os.Getenv("TRUSTED_PROXIES")),
		client:   &http.Client{Timeout: 20 * time.Second},
	}
	a.conv.mode = convertMode(env("WAV_TO_FLAC", "all"))
	for _, d := range []string{a.lib, a.inbox, a.tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			log.Fatal(err)
		}
	}
	if err := dropPrivileges(a.data); err != nil {
		log.Fatalf("drop privileges: %v", err)
	}
	// leftovers from interrupted uploads
	if old, _ := filepath.Glob(filepath.Join(a.tmp, "*")); len(old) > 0 {
		for _, f := range old {
			os.RemoveAll(f)
		}
	}

	var err error
	if a.db, err = openDB(a.data); err != nil {
		log.Fatal(err)
	}
	if a.password == "" {
		log.Println("WARNING: DLLOCAL_PASSWORD が未設定のため認証は無効です")
	}
	if a.key, err = a.sessionKey(); err != nil {
		log.Fatal(err)
	}
	registerMimeTypes()
	go a.backfillCreators()
	go a.backfillDurations()
	stopConverter := a.startConverter()

	srv := &http.Server{
		Addr:              ":" + env("PORT", "8000"),
		Handler:           a.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		log.Printf("listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	stopConverter()
	a.db.Close()
}

func healthcheck() int {
	c := http.Client{Timeout: 3 * time.Second}
	res, err := c.Get(fmt.Sprintf("http://127.0.0.1:%s/healthz", env("PORT", "8000")))
	if err != nil || res.StatusCode != 200 {
		return 1
	}
	return 0
}

func registerMimeTypes() {
	for ext, typ := range map[string]string{
		".mp3": "audio/mpeg", ".wav": "audio/wav", ".flac": "audio/flac", ".m4a": "audio/mp4",
		".aac": "audio/aac", ".ogg": "audio/ogg", ".opus": "audio/ogg",
		".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime",
		".bmp": "image/bmp", ".webmanifest": "application/manifest+json",
		".woff2": "font/woff2", ".woff": "font/woff",
	} {
		mime.AddExtensionType(ext, typ)
	}
}
