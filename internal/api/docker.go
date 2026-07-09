package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// dockerAvailable, docker CLI'nin varlığını kontrol eder.
func dockerAvailable() bool {
	_, err := exec.LookPath("docker")
	return err == nil
}

// dockerCLI, docker komutunu zaman aşımıyla çalıştırır.
func dockerCLI(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "docker", args...).CombinedOutput()
}

func (s *Server) handleDockerContainers(w http.ResponseWriter, r *http.Request) {
	if !dockerAvailable() {
		jsonError(w, http.StatusNotImplemented, "docker kurulu değil")
		return
	}
	// Her satır tek bir JSON nesnesidir (docker'ın satır-json biçimi).
	out, err := dockerCLI(r.Context(), "ps", "-a", "--no-trunc", "--format", "{{json .}}")
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "docker ps hata: "+strings.TrimSpace(string(out)))
		return
	}
	writeJSON(w, map[string]any{"containers": parseJSONLines(out)})
}

func (s *Server) handleDockerImages(w http.ResponseWriter, r *http.Request) {
	if !dockerAvailable() {
		jsonError(w, http.StatusNotImplemented, "docker kurulu değil")
		return
	}
	out, err := dockerCLI(r.Context(), "images", "--format", "{{json .}}")
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "docker images hata: "+strings.TrimSpace(string(out)))
		return
	}
	writeJSON(w, map[string]any{"images": parseJSONLines(out)})
}

func (s *Server) handleDockerLogs(w http.ResponseWriter, r *http.Request) {
	if !dockerAvailable() {
		jsonError(w, http.StatusNotImplemented, "docker kurulu değil")
		return
	}
	id := r.URL.Query().Get("id")
	if !validContainerID(id) {
		jsonError(w, http.StatusBadRequest, "geçersiz konteyner kimliği")
		return
	}
	out, err := dockerCLI(r.Context(), "logs", "--tail", "200", id)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "docker logs hata: "+strings.TrimSpace(string(out)))
		return
	}
	writeJSON(w, map[string]any{"logs": string(out)})
}

var allowedDockerActions = map[string]bool{
	"start": true, "stop": true, "restart": true, "pause": true,
	"unpause": true, "rm": true,
}

func (s *Server) handleDockerAction(w http.ResponseWriter, r *http.Request) {
	if !dockerAvailable() {
		jsonError(w, http.StatusNotImplemented, "docker kurulu değil")
		return
	}
	var req struct {
		ID     string `json:"id"`
		Action string `json:"action"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if !allowedDockerActions[req.Action] {
		jsonError(w, http.StatusBadRequest, "izin verilmeyen eylem")
		return
	}
	if !validContainerID(req.ID) {
		jsonError(w, http.StatusBadRequest, "geçersiz konteyner kimliği")
		return
	}
	args := []string{req.Action}
	if req.Action == "rm" {
		args = append(args, "-f")
	}
	args = append(args, req.ID)
	out, err := dockerCLI(r.Context(), args...)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, strings.TrimSpace(string(out))+" ("+err.Error()+")")
		return
	}
	writeJSON(w, map[string]any{"ok": true, "output": string(out)})
}

// validContainerID, kimlik/ad için güvenli karakter kümesini zorunlu kılar.
func validContainerID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, c := range id {
		ok := c == '_' || c == '-' || c == '.' ||
			(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !ok {
			return false
		}
	}
	return true
}

// parseJSONLines, docker'ın satır başına bir JSON nesnesi çıktısını diziye çevirir.
func parseJSONLines(out []byte) []map[string]any {
	list := []map[string]any{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err == nil {
			list = append(list, m)
		}
	}
	return list
}
