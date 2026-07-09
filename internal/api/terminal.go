package api

import (
	"context"
	"net/http"
	"os/exec"
	"time"
)

// handleTerminalExec, tek seferlik bir komut çalıştırır (etkileşimli PTY değil).
// Komut kullanıcının varsayılan kabuğunda `sh -c` ile koşar; böylece boru,
// yönlendirme ve değişkenler beklendiği gibi çalışır.
func (s *Server) handleTerminalExec(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Command string `json:"command"`
		Cwd     string `json:"cwd"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Command == "" {
		jsonError(w, http.StatusBadRequest, "komut boş")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "sh", "-c", req.Command)
	if req.Cwd != "" {
		cmd.Dir = req.Cwd
	}
	// stdout ve stderr birleştirilir; terminalde tek akış gösterilir.
	out, err := cmd.CombinedOutput()

	resp := map[string]any{"output": string(out), "exitCode": 0}
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			resp["output"] = string(out) + "\n[kaptan] komut 60 sn içinde bitmedi, sonlandırıldı"
			resp["exitCode"] = 124
		} else if ee, ok := err.(*exec.ExitError); ok {
			resp["exitCode"] = ee.ExitCode()
		} else {
			resp["output"] = string(out) + "\n[kaptan] çalıştırılamadı: " + err.Error()
			resp["exitCode"] = 127
		}
	}
	writeJSON(w, resp)
}
