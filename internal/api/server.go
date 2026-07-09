// Package api, Kaptan'ın HTTP API'sini ve middleware'lerini içerir.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/mwlih28/gitth/internal/auth"
	"github.com/mwlih28/gitth/internal/config"
	"github.com/mwlih28/gitth/internal/sysinfo"
)

const sessionCookie = "kaptan_session"

// Server, tüm API bağımlılıklarını bir arada tutar.
type Server struct {
	Version   string
	Config    *config.Manager
	Sessions  *auth.Sessions
	Collector *sysinfo.Collector
	loginRate *auth.RateLimiter
	host      sysinfo.Host
}

// NewServer, API sunucusunu kurar ve /api altındaki tüm rotaları döner.
func NewServer(version string, cfg *config.Manager, col *sysinfo.Collector) *Server {
	return &Server{
		Version:   version,
		Config:    cfg,
		Sessions:  auth.NewSessions(),
		Collector: col,
		loginRate: auth.NewRateLimiter(10, 5*time.Minute),
		host:      sysinfo.ReadHost(),
	}
}

// Routes, /api önekli http.Handler döner.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.auth(s.handleLogout))
	mux.HandleFunc("GET /api/me", s.auth(s.handleMe))

	mux.HandleFunc("GET /api/metrics/stream", s.auth(s.handleMetricsStream))
	mux.HandleFunc("GET /api/processes", s.auth(s.handleProcesses))
	mux.HandleFunc("POST /api/processes/kill", s.auth(s.handleProcessKill))

	mux.HandleFunc("GET /api/files", s.auth(s.handleFilesList))
	mux.HandleFunc("GET /api/files/read", s.auth(s.handleFileRead))
	mux.HandleFunc("GET /api/files/download", s.auth(s.handleFileDownload))
	mux.HandleFunc("POST /api/files/write", s.auth(s.handleFileWrite))
	mux.HandleFunc("POST /api/files/mkdir", s.auth(s.handleFileMkdir))
	mux.HandleFunc("POST /api/files/rename", s.auth(s.handleFileRename))
	mux.HandleFunc("POST /api/files/delete", s.auth(s.handleFileDelete))
	mux.HandleFunc("POST /api/files/upload", s.auth(s.handleFileUpload))

	mux.HandleFunc("POST /api/terminal/exec", s.auth(s.handleTerminalExec))

	mux.HandleFunc("GET /api/services", s.auth(s.handleServicesList))
	mux.HandleFunc("POST /api/services/action", s.auth(s.handleServiceAction))

	mux.HandleFunc("GET /api/docker/containers", s.auth(s.handleDockerContainers))
	mux.HandleFunc("GET /api/docker/images", s.auth(s.handleDockerImages))
	mux.HandleFunc("GET /api/docker/logs", s.auth(s.handleDockerLogs))
	mux.HandleFunc("POST /api/docker/action", s.auth(s.handleDockerAction))

	mux.HandleFunc("GET /api/cron", s.auth(s.handleCronGet))
	mux.HandleFunc("POST /api/cron", s.auth(s.handleCronSave))

	mux.HandleFunc("POST /api/settings/password", s.auth(s.handlePasswordChange))

	return s.csrf(mux)
}

// csrf: durum değiştiren isteklerde özel başlık zorunludur. Tarayıcı bu
// başlığı siteler arası basit isteklere ekleyemeyeceği için CSRF engellenir.
func (s *Server) csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Header.Get("X-Kaptan") == "" {
				jsonError(w, http.StatusForbidden, "X-Kaptan başlığı eksik")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// auth, geçerli oturum çerezi ister.
func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			jsonError(w, http.StatusUnauthorized, "oturum gerekli")
			return
		}
		if _, ok := s.Sessions.Get(c.Value); !ok {
			jsonError(w, http.StatusUnauthorized, "oturum geçersiz veya süresi dolmuş")
			return
		}
		next(w, r)
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.loginRate.Allow(clientIP(r)) {
		jsonError(w, http.StatusTooManyRequests, "çok fazla deneme; 5 dakika sonra tekrar deneyin")
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	cfg := s.Config.Get()
	if req.Username != cfg.Username || !auth.VerifyPassword(cfg.PasswordHash, req.Password) {
		// Kaba kuvveti yavaşlatmak için küçük bir gecikme
		time.Sleep(400 * time.Millisecond)
		jsonError(w, http.StatusUnauthorized, "kullanıcı adı veya parola hatalı")
		return
	}
	token, err := s.Sessions.Create(req.Username)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "oturum oluşturulamadı")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(auth.SessionTTL.Seconds()),
	})
	writeJSON(w, map[string]any{"ok": true, "username": req.Username})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.Sessions.Delete(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"username": s.Config.Get().Username,
		"version":  s.Version,
		"host":     s.host,
	})
}

// handleMetricsStream: önce geçmiş, ardından her örnek SSE olarak akar.
func (s *Server) handleMetricsStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		jsonError(w, http.StatusInternalServerError, "akış desteklenmiyor")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, history := s.Collector.Subscribe()
	defer s.Collector.Unsubscribe(ch)

	writeSSE(w, "history", map[string]any{"samples": history, "host": s.host})
	flusher.Flush()

	for {
		select {
		case <-r.Context().Done():
			return
		case sample := <-ch:
			writeSSE(w, "sample", sample)
			flusher.Flush()
		}
	}
}

func writeSSE(w http.ResponseWriter, event string, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw)
}

func (s *Server) handleProcesses(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"processes": s.Collector.ListProcesses()})
}

func (s *Server) handleProcessKill(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PID    int    `json:"pid"`
		Signal string `json:"signal"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.PID <= 1 {
		jsonError(w, http.StatusBadRequest, "geçersiz pid")
		return
	}
	if err := sysinfo.KillProcess(req.PID, req.Signal); err != nil {
		jsonError(w, http.StatusInternalServerError, "sinyal gönderilemedi: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handlePasswordChange(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if len(req.New) < 8 {
		jsonError(w, http.StatusBadRequest, "yeni parola en az 8 karakter olmalı")
		return
	}
	cfg := s.Config.Get()
	if !auth.VerifyPassword(cfg.PasswordHash, req.Current) {
		jsonError(w, http.StatusUnauthorized, "mevcut parola hatalı")
		return
	}
	hash, err := auth.HashPassword(req.New)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "parola özetlenemedi")
		return
	}
	cfg.PasswordHash = hash
	if err := s.Config.Set(cfg); err != nil {
		jsonError(w, http.StatusInternalServerError, "yapılandırma kaydedilemedi: "+err.Error())
		return
	}
	s.Sessions.DeleteAll() // tüm cihazlarda yeniden giriş istenir
	writeJSON(w, map[string]any{"ok": true})
}

// --- yardımcılar ---

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("json yazılamadı: %v", err)
	}
}

func jsonError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// readJSON, gövdeyi çözer; hata durumunda yanıtı kendisi yazar ve false döner.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
	if err := dec.Decode(v); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			jsonError(w, http.StatusRequestEntityTooLarge, "istek gövdesi çok büyük")
		} else {
			jsonError(w, http.StatusBadRequest, "geçersiz JSON: "+err.Error())
		}
		return false
	}
	return true
}

// requireAbsPath, dosya API'lerinde ortak yol doğrulamasıdır.
func requireAbsPath(w http.ResponseWriter, p string) (string, bool) {
	if p == "" || !strings.HasPrefix(p, "/") {
		jsonError(w, http.StatusBadRequest, "mutlak bir yol gerekli")
		return "", false
	}
	return p, true
}
