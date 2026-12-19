package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const sessionSeconds = 30 * 86400

var publicAPI = map[string]bool{"/api/login": true, "/api/logout": true, "/api/session": true, "/api/version": true, "/api/openapi.json": true}

// sessionKey is derived from the secret and the password, so changing the
// password invalidates existing sessions.
func (a *App) sessionKey() ([]byte, error) {
	secret := os.Getenv("DLLOCAL_SECRET")
	if secret == "" {
		f := filepath.Join(a.data, "secret")
		b, err := os.ReadFile(f)
		if err != nil {
			raw := make([]byte, 32)
			rand.Read(raw)
			b = []byte(hex.EncodeToString(raw))
			if err := os.WriteFile(f, b, 0o600); err != nil {
				return nil, err
			}
		}
		secret = strings.TrimSpace(string(b))
	}
	sum := sha256.Sum256([]byte(secret + ":" + a.password))
	return sum[:], nil
}

func (a *App) sign(payload string) string {
	m := hmac.New(sha256.New, a.key)
	m.Write([]byte(payload))
	return hex.EncodeToString(m.Sum(nil))
}

func (a *App) makeToken() string {
	exp := strconv.FormatInt(time.Now().Unix()+sessionSeconds, 10)
	return exp + "." + a.sign(exp)
}

func (a *App) validToken(token string) bool {
	exp, sig, ok := strings.Cut(token, ".")
	if !ok {
		return false
	}
	n, err := strconv.ParseInt(exp, 10, 64)
	return err == nil && n > time.Now().Unix() && hmac.Equal([]byte(sig), []byte(a.sign(exp)))
}

func (a *App) authenticated(r *http.Request) bool {
	if a.password == "" {
		return true
	}
	if tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return a.validToken(strings.TrimSpace(tok))
	}
	c, err := r.Cookie("session")
	return err == nil && a.validToken(c.Value)
}

func (a *App) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if (strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/library/")) && !publicAPI[p] && !a.authenticated(r) {
			fail(w, http.StatusUnauthorized, "認証が必要です")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type loginLimiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

// blocked reports whether ip has 5+ failures in the last 5 minutes.
func (l *loginLimiter) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(ip)) >= 5
}

func (l *loginLimiter) recent(ip string) []time.Time {
	var keep []time.Time
	for _, t := range l.failures[ip] {
		if time.Since(t) < 5*time.Minute {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		delete(l.failures, ip)
	} else {
		l.failures[ip] = keep
	}
	return keep
}

func (l *loginLimiter) fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.failures == nil {
		l.failures = map[string][]time.Time{}
	}
	l.failures[ip] = append(l.recent(ip), time.Now())
}

func (l *loginLimiter) reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, ip)
}

// clientIP returns the caller's IP, following X-Forwarded-For only through trusted proxies.
func (a *App) clientIP(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !a.trusted(host) {
		return host
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		h := strings.TrimSpace(hops[i])
		if net.ParseIP(h) == nil {
			break
		}
		host = h
		if !a.trusted(h) {
			break
		}
	}
	return host
}

func (a *App) trusted(host string) bool {
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	for _, n := range a.proxies {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// parseProxies parses comma-separated IPs/CIDRs; empty means loopback and private ranges.
func parseProxies(s string) []*net.IPNet {
	if strings.TrimSpace(s) == "" {
		s = "127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7"
	}
	var nets []*net.IPNet
	for _, v := range strings.Split(s, ",") {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if !strings.Contains(v, "/") {
			if strings.Contains(v, ":") {
				v += "/128"
			} else {
				v += "/32"
			}
		}
		if _, n, err := net.ParseCIDR(v); err == nil {
			nets = append(nets, n)
		} else {
			log.Printf("WARNING: TRUSTED_PROXIES を無視: %q", v)
		}
	}
	return nets
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password   string `json:"password"`
		IssueToken bool   `json:"issue_token"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil {
		fail(w, http.StatusUnprocessableEntity, "invalid body")
		return
	}
	ip := a.clientIP(r)
	if a.limiter.blocked(ip) {
		fail(w, http.StatusTooManyRequests, "試行回数が多すぎます。しばらく待ってください")
		return
	}
	if a.password == "" || subtle.ConstantTimeCompare([]byte(body.Password), []byte(a.password)) != 1 {
		a.limiter.fail(ip)
		time.Sleep(500 * time.Millisecond)
		fail(w, http.StatusUnauthorized, "パスワードが違います")
		return
	}
	a.limiter.reset(ip)
	token := a.makeToken()
	http.SetCookie(w, &http.Cookie{
		Name: "session", Value: token, Path: "/", MaxAge: sessionSeconds,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r),
	})
	resp := map[string]any{"ok": true}
	if body.IssueToken {
		resp["token"] = token
		resp["expires_in"] = sessionSeconds
	}
	writeJSON(w, 200, resp)
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "session", Path: "/", MaxAge: -1, HttpOnly: true})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// refreshToken issues a new token to an already authenticated client, extending its expiry.
func (a *App) refreshToken(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"token": a.makeToken(), "expires_in": sessionSeconds})
}

func (a *App) session(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]bool{
		"auth_required": a.password != "",
		"authenticated": a.authenticated(r),
	})
}
