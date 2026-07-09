package api

import (
	"context"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

type service struct {
	Unit        string `json:"unit"`
	Load        string `json:"load"`
	Active      string `json:"active"`
	Sub         string `json:"sub"`
	Description string `json:"description"`
}

// handleServicesList, systemctl ile çalışan/yüklü servisleri listeler.
func (s *Server) handleServicesList(w http.ResponseWriter, r *http.Request) {
	if _, err := exec.LookPath("systemctl"); err != nil {
		jsonError(w, http.StatusNotImplemented, "bu sistemde systemd yok")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "systemctl", "list-units",
		"--type=service", "--all", "--no-legend", "--no-pager", "--plain").Output()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "systemctl çalıştırılamadı: "+err.Error())
		return
	}
	var list []service
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		list = append(list, service{
			Unit:        fields[0],
			Load:        fields[1],
			Active:      fields[2],
			Sub:         fields[3],
			Description: strings.Join(fields[4:], " "),
		})
	}
	writeJSON(w, map[string]any{"services": list})
}

var allowedServiceActions = map[string]bool{
	"start": true, "stop": true, "restart": true, "reload": true,
	"enable": true, "disable": true,
}

func (s *Server) handleServiceAction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Unit   string `json:"unit"`
		Action string `json:"action"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if !allowedServiceActions[req.Action] {
		jsonError(w, http.StatusBadRequest, "izin verilmeyen eylem")
		return
	}
	// Birim adı systemctl'e argüman olarak verilir; kabuk araya girmez.
	if req.Unit == "" || strings.ContainsAny(req.Unit, " \t;|&") {
		jsonError(w, http.StatusBadRequest, "geçersiz birim adı")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "systemctl", req.Action, req.Unit).CombinedOutput()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, strings.TrimSpace(string(out))+" ("+err.Error()+")")
		return
	}
	writeJSON(w, map[string]any{"ok": true, "output": string(out)})
}
