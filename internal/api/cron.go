package api

import (
	"context"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// handleCronGet, geçerli kullanıcının crontab'ını ham metin olarak döner.
func (s *Server) handleCronGet(w http.ResponseWriter, r *http.Request) {
	if _, err := exec.LookPath("crontab"); err != nil {
		jsonError(w, http.StatusNotImplemented, "crontab bulunamadı")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "crontab", "-l").CombinedOutput()
	if err != nil {
		// "no crontab for user" hata değil, boş tablo demektir.
		if strings.Contains(string(out), "no crontab") {
			writeJSON(w, map[string]any{"content": ""})
			return
		}
		jsonError(w, http.StatusInternalServerError, "crontab okunamadı: "+strings.TrimSpace(string(out)))
		return
	}
	writeJSON(w, map[string]any{"content": string(out)})
}

// handleCronSave, gönderilen ham metni `crontab -` ile yükler.
func (s *Server) handleCronSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content string `json:"content"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if _, err := exec.LookPath("crontab"); err != nil {
		jsonError(w, http.StatusNotImplemented, "crontab bulunamadı")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	content := req.Content
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	cmd := exec.CommandContext(ctx, "crontab", "-")
	cmd.Stdin = strings.NewReader(content)
	if out, err := cmd.CombinedOutput(); err != nil {
		jsonError(w, http.StatusBadRequest, "crontab kaydedilemedi: "+strings.TrimSpace(string(out)))
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}
