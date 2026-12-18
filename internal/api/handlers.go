package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"portpanel/internal/auth"
	"portpanel/internal/config"
	"portpanel/internal/core"
	"portpanel/internal/hostcompat"
	"portpanel/internal/model"
)

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, &model.ValidationError{Code: "bad_id", Msg: "invalid id"}
	}
	return id, nil
}

func force(r *http.Request) bool { return r.URL.Query().Get("force") == "1" }

// ---- forwards ----

func (s *Server) listForwards(w http.ResponseWriter, r *http.Request) {
	fwds, err := s.Core.List(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, fwds)
}

func (s *Server) createForward(w http.ResponseWriter, r *http.Request) {
	var f model.Forward
	if err := readJSON(r, &f, 16<<10); err != nil {
		s.fail(w, err)
		return
	}
	ctx, cancel := detached(r)
	defer cancel()
	out, err := s.Core.Create(ctx, f, force(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.DB.Audit(ctx, clientIP(r), "forward_create", fmt.Sprintf("#%d %s %d -> %s:%d", out.ID, out.Protocol, out.ListenPort, out.TargetIP, out.TargetPort))
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) updateForward(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	var f model.Forward
	if err := readJSON(r, &f, 16<<10); err != nil {
		s.fail(w, err)
		return
	}
	f.ID = id
	ctx, cancel := detached(r)
	defer cancel()
	out, err := s.Core.Update(ctx, f, force(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.DB.Audit(ctx, clientIP(r), "forward_update", fmt.Sprintf("#%d %s %d -> %s:%d", out.ID, out.Protocol, out.ListenPort, out.TargetIP, out.TargetPort))
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteForward(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	ctx, cancel := detached(r)
	defer cancel()
	if err := s.Core.Delete(ctx, id); err != nil {
		s.fail(w, err)
		return
	}
	s.DB.Audit(ctx, clientIP(r), "forward_delete", fmt.Sprintf("#%d", id))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) toggleForward(enabled bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r)
		if err != nil {
			s.fail(w, err)
			return
		}
		ctx, cancel := detached(r)
		defer cancel()
		out, err := s.Core.SetEnabled(ctx, id, enabled, force(r))
		if err != nil {
			s.fail(w, err)
			return
		}
		s.DB.Audit(ctx, clientIP(r), map[bool]string{true: "forward_enable", false: "forward_disable"}[enabled], fmt.Sprintf("#%d", id))
		writeJSON(w, http.StatusOK, out)
	}
}

func (s *Server) resetForward(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := s.Core.ResetTraffic(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	s.DB.Audit(r.Context(), clientIP(r), "traffic_reset", fmt.Sprintf("#%d", id))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) resetAllForwards(w http.ResponseWriter, r *http.Request) {
	if err := s.Core.ResetTraffic(r.Context(), 0); err != nil {
		s.fail(w, err)
		return
	}
	s.DB.Audit(r.Context(), clientIP(r), "traffic_reset", "all forwards")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) resetServer(w http.ResponseWriter, r *http.Request) {
	if err := s.Core.ResetServerTraffic(r.Context()); err != nil {
		s.fail(w, err)
		return
	}
	s.DB.Audit(r.Context(), clientIP(r), "traffic_reset", "server")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---- live stream (Server-Sent Events: one-way, no extra dependency) ----

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "no_stream", "streaming unsupported")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 3000\n\n")
	fl.Flush()

	ch, leave := s.Hub.Subscribe()
	defer leave()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			if _, err := fmt.Fprintf(w, "data: %s\n\n", msg); err != nil {
				return
			}
			fl.Flush()
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

// ---- backup ----

func (s *Server) downloadBackup(w http.ResponseWriter, r *http.Request) {
	b, err := s.Core.Export(r.Context(), s.Version)
	if err != nil {
		s.fail(w, err)
		return
	}
	name := fmt.Sprintf("portpanel-%s-%s.json", safeName(s.Static.Hostname), time.Now().Format("20060102-1504"))
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(b)
	s.DB.Audit(r.Context(), clientIP(r), "backup_download", "")
}

func safeName(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '-'
	}, s)
}

// restoreBackup accepts the raw backup file as the request body.
// Query: mode=replace|merge, traffic=1 (keep totals), dry=1 (preview only).
func (s *Server) restoreBackup(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 10<<20))
	if err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "backup file is too large (max 10 MB)")
		return
	}
	b, err := core.ParseBackup(raw)
	if err != nil {
		s.fail(w, err)
		return
	}
	q := r.URL.Query()
	ctx, cancel := detached(r)
	defer cancel()
	res, err := s.Core.Restore(ctx, b, q.Get("mode"), q.Get("traffic") == "1", q.Get("dry") == "1", s.Version)
	if err != nil {
		var ve *model.ValidationError
		if errors.As(err, &ve) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": ve.Code, "message": ve.Msg, "result": res})
			return
		}
		s.fail(w, err)
		return
	}
	if !res.DryRun {
		s.DB.Audit(ctx, clientIP(r), "backup_restore", fmt.Sprintf("%s added=%d skipped=%d", res.Mode, res.Added, res.Skipped))
	}
	writeJSON(w, http.StatusOK, res)
}

// ---- settings ----

func (s *Server) restartForwarding(w http.ResponseWriter, r *http.Request) {
	n, err := s.Core.RestartForwarding(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.DB.Audit(r.Context(), clientIP(r), "restart_forwarding", fmt.Sprintf("cut=%d", n))
	writeJSON(w, http.StatusOK, map[string]any{"cut": n, "status": hostcompat.ConntrackNow()})
}

// retired: old floating IPs whose clients are moved to the new address.
func (s *Server) getRetired(w http.ResponseWriter, r *http.Request) {
	ips, primary := s.Core.Retired(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"ips": ips, "primary": primary})
}

func (s *Server) putRetired(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IPs []string `json:"ips"`
	}
	if err := readJSON(r, &body, 4<<10); err != nil {
		s.fail(w, err)
		return
	}
	n, err := s.Core.SetRetired(r.Context(), body.IPs)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.DB.Audit(r.Context(), clientIP(r), "settings_retired", fmt.Sprintf("ips=%s cut=%d", strings.Join(body.IPs, ","), n))
	ips, primary := s.Core.Retired(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"ips": ips, "primary": primary, "cut": n})
}

// connections: the kernel's connection table (limit and idle timeout).
func (s *Server) getConnections(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"policy": config.LoadConntrack(r.Context(), s.DB), "status": hostcompat.ConntrackNow(),
	})
}

func (s *Server) putConnections(w http.ResponseWriter, r *http.Request) {
	var p hostcompat.ConntrackPolicy
	if err := readJSON(r, &p, 1<<10); err != nil {
		s.fail(w, err)
		return
	}
	if err := p.Validate(hostcompat.MemMiB()); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_settings", err.Error())
		return
	}
	if err := config.SaveConntrack(r.Context(), s.DB, p); err != nil {
		s.fail(w, err)
		return
	}
	// applied right away; nothing restarts and no connection is dropped
	hostcompat.SetConntrackPolicy(p)
	hostcompat.TuneConntrack()
	s.DB.Audit(r.Context(), clientIP(r), "settings_connections", fmt.Sprintf("max=%d idle=%d", p.Max, p.IdleTimeout))
	writeJSON(w, http.StatusOK, map[string]any{"policy": p, "status": hostcompat.ConntrackNow()})
}

func (s *Server) getPanel(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"panel": s.Panel, "user": s.Auth.User()})
}

func (s *Server) putPanel(w http.ResponseWriter, r *http.Request) {
	var p config.Panel
	if err := readJSON(r, &p, 8<<10); err != nil {
		s.fail(w, err)
		return
	}
	if err := p.Validate(); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_settings", err.Error())
		return
	}
	fwds, err := s.Core.List(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	for _, f := range fwds {
		if f.ListenPort == p.Port && f.Protocol.HasTCP() {
			writeErr(w, http.StatusBadRequest, "port_taken", fmt.Sprintf("port %d is used by a forward", p.Port))
			return
		}
	}
	if err := config.Save(r.Context(), s.DB, p); err != nil {
		s.fail(w, err)
		return
	}
	s.DB.Audit(r.Context(), clientIP(r), "settings_panel", fmt.Sprintf("port=%d path=%s tls=%v", p.Port, p.BasePath, p.TLS()))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "panel": p, "restarting": true})
	if s.Restart != nil {
		go func() { time.Sleep(700 * time.Millisecond); s.Restart() }()
	}
}

func (s *Server) putAccount(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CurrentPassword string `json:"current_password"`
		Username        string `json:"username"`
		NewPassword     string `json:"new_password"`
	}
	if err := readJSON(r, &in, 4<<10); err != nil {
		s.fail(w, err)
		return
	}
	if !s.Auth.CheckPassword(in.CurrentPassword) {
		writeErr(w, http.StatusBadRequest, "bad_password", "current password is wrong")
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if in.Username != "" && (len(in.Username) < 3 || len(in.Username) > 32) {
		writeErr(w, http.StatusBadRequest, "bad_username", "username must be 3-32 characters")
		return
	}
	if in.NewPassword != "" && (len(in.NewPassword) < 8 || len(in.NewPassword) > 72) {
		writeErr(w, http.StatusBadRequest, "weak_password", "password must be 8-72 characters")
		return
	}
	if err := auth.SetCredentials(r.Context(), s.DB, in.Username, in.NewPassword); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.Auth.Reload(r.Context()); err != nil {
		s.fail(w, err)
		return
	}
	s.DB.Audit(r.Context(), clientIP(r), "settings_account", "")
	// password change invalidates all sessions; issue a fresh one for this browser
	tok, exp, err := s.Auth.Login(s.Auth.User(), firstNonEmpty(in.NewPassword, in.CurrentPassword), clientIP(r))
	if err == nil {
		s.setCookie(w, r, tok, exp)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": s.Auth.User()})
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
