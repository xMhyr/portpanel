// Package api is the HTTP layer: JSON API, live stream and the embedded UI.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"portpanel/internal/auth"
	"portpanel/internal/config"
	"portpanel/internal/core"
	"portpanel/internal/db"
	"portpanel/internal/model"
	"portpanel/internal/stats"
	"portpanel/internal/sysinfo"
	"portpanel/internal/webui"
)

const cookieName = "pp_session"

// Server serves the panel.
type Server struct {
	Version string
	DB      *db.DB
	Core    *core.Service
	Auth    *auth.Auth
	Hub     *stats.Hub
	Files   *webui.Files
	Panel   config.Panel
	Static  sysinfo.Static
	Log     *slog.Logger
	// Restart is called after panel settings change (systemd restarts us).
	Restart func()
}

// Handler builds the HTTP handler. Everything outside the secret base path
// returns a bare 404 so scanners cannot tell a panel is running.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("GET /api/session", s.session)

	a := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.authed(h)) }
	a("GET /api/info", s.info)
	a("GET /api/forwards", s.listForwards)
	a("POST /api/forwards", s.createForward)
	a("PUT /api/forwards/{id}", s.updateForward)
	a("DELETE /api/forwards/{id}", s.deleteForward)
	a("POST /api/forwards/{id}/enable", s.toggleForward(true))
	a("POST /api/forwards/{id}/disable", s.toggleForward(false))
	a("POST /api/forwards/{id}/reset", s.resetForward)
	a("POST /api/traffic/reset-forwards", s.resetAllForwards)
	a("POST /api/traffic/reset-server", s.resetServer)
	a("GET /api/stream", s.stream)
	a("GET /api/backup", s.downloadBackup)
	a("POST /api/backup/restore", s.restoreBackup)
	a("GET /api/settings/panel", s.getPanel)
	a("PUT /api/settings/panel", s.putPanel)
	a("PUT /api/settings/account", s.putAccount)
	a("GET /api/settings/connections", s.getConnections)
	a("PUT /api/settings/connections", s.putConnections)
	a("POST /api/connections/restart", s.restartForwarding)
	a("GET /api/settings/retired", s.getRetired)
	a("PUT /api/settings/retired", s.putRetired)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
	})
	mux.HandleFunc("/", s.static)

	base := s.Panel.BasePath
	inner := http.StripPrefix(strings.TrimSuffix(base, "/"), mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == strings.TrimSuffix(base, "/") && base != "/" {
			http.Redirect(w, r, base, http.StatusMovedPermanently)
			return
		}
		if !strings.HasPrefix(r.URL.Path, base) {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		inner.ServeHTTP(w, r)
	})
}

func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/")
	if p == "" {
		p = "index.html"
	}
	if !s.Files.Serve(w, r, p) {
		if p == "index.html" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write([]byte("PortPanel: the web UI was not built into this binary.\nBuild it with: cd web && npm ci && npm run build, then rebuild the Go binary.\n"))
			return
		}
		http.NotFound(w, r)
	}
}

// ---- helpers ----

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

type apiError struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func writeErr(w http.ResponseWriter, code int, errCode, msg string) {
	writeJSON(w, code, apiError{Error: errCode, Message: msg})
}

// fail maps service errors to HTTP responses.
func (s *Server) fail(w http.ResponseWriter, err error) {
	var ve *model.ValidationError
	switch {
	case errors.As(err, &ve):
		writeErr(w, http.StatusBadRequest, ve.Code, ve.Msg)
	case core.IsNotFound(err):
		writeErr(w, http.StatusNotFound, "not_found", "not found")
	default:
		s.Log.Error("request failed", "err", err)
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
	}
}

func readJSON(r *http.Request, v any, limit int64) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, limit))
	if err := dec.Decode(v); err != nil {
		return &model.ValidationError{Code: "bad_json", Msg: "invalid request body"}
	}
	return nil
}

// authed requires a valid session. Mutating requests also need the custom
// X-Requested-With header, which a cross-site form or image cannot send
// (CSRF protection on top of SameSite=Strict cookies).
func (s *Server) authed(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil || !s.Auth.Verify(c.Value) {
			writeErr(w, http.StatusUnauthorized, "unauthorized", "login required")
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("X-Requested-With") != "portpanel" {
			writeErr(w, http.StatusForbidden, "csrf", "missing request header")
			return
		}
		h(w, r)
	})
}

func (s *Server) setCookie(w http.ResponseWriter, r *http.Request, val string, exp time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: val, Path: s.Panel.BasePath, Expires: exp,
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil,
	})
}

// ---- auth ----

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Username, Password string }
	if err := readJSON(r, &in, 4<<10); err != nil {
		s.fail(w, err)
		return
	}
	ip := clientIP(r)
	tok, exp, err := s.Auth.Login(in.Username, in.Password, ip)
	if err != nil {
		code := "bad_credentials"
		if errors.Is(err, auth.ErrLocked) {
			code = "locked"
		}
		s.DB.Audit(r.Context(), ip, "login_failed", in.Username)
		time.Sleep(500 * time.Millisecond)
		writeErr(w, http.StatusUnauthorized, code, err.Error())
		return
	}
	s.DB.Audit(r.Context(), ip, "login", "")
	s.setCookie(w, r, tok, exp)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": s.Auth.User()})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.setCookie(w, r, "", time.Unix(1, 0))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(cookieName)
	ok := err == nil && s.Auth.Verify(c.Value)
	resp := map[string]any{"authenticated": ok}
	if ok {
		resp["user"] = s.Auth.User()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) info(w http.ResponseWriter, r *http.Request) {
	ready, engErr := s.Core.EngineStatus()
	writeJSON(w, http.StatusOK, map[string]any{
		"version": s.Version,
		"host":    s.Static,
		"engine":  map[string]any{"ready": ready, "error": engErr},
		"user":    s.Auth.User(),
		"tls":     s.Panel.TLS(),
	})
}

// ---- context helper for background-safe operations ----

func detached(r *http.Request) (context.Context, context.CancelFunc) {
	// Changes must finish even if the browser disconnects mid-request.
	return context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
}
