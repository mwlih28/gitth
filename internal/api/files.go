package api

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	maxEditSize   = 2 << 20   // düzenleyicide açılabilecek en büyük dosya
	maxUploadSize = 512 << 20 // tek seferde yüklenebilecek en büyük dosya
)

type fileEntry struct {
	Name    string `json:"name"`
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size"`
	Mode    string `json:"mode"`
	ModTime int64  `json:"modTime"` // unix ms
	Link    string `json:"link,omitempty"`
}

func (s *Server) handleFilesList(w http.ResponseWriter, r *http.Request) {
	dir, ok := requireAbsPath(w, r.URL.Query().Get("path"))
	if !ok {
		return
	}
	dir = filepath.Clean(dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "dizin okunamadı: "+err.Error())
		return
	}
	list := make([]fileEntry, 0, len(entries))
	for _, e := range entries {
		fe := fileEntry{Name: e.Name(), IsDir: e.IsDir()}
		full := filepath.Join(dir, e.Name())
		if info, err := e.Info(); err == nil {
			fe.Size = info.Size()
			fe.Mode = info.Mode().String()
			fe.ModTime = info.ModTime().UnixMilli()
			if info.Mode()&os.ModeSymlink != 0 {
				if target, err := os.Readlink(full); err == nil {
					fe.Link = target
				}
				// Sembolik bağın hedefi dizinse dizin gibi gezilebilsin
				if st, err := os.Stat(full); err == nil && st.IsDir() {
					fe.IsDir = true
				}
			}
		}
		list = append(list, fe)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].IsDir != list[j].IsDir {
			return list[i].IsDir
		}
		return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
	})
	writeJSON(w, map[string]any{"path": dir, "entries": list})
}

func (s *Server) handleFileRead(w http.ResponseWriter, r *http.Request) {
	path, ok := requireAbsPath(w, r.URL.Query().Get("path"))
	if !ok {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		jsonError(w, http.StatusNotFound, "dosya bulunamadı: "+err.Error())
		return
	}
	if info.IsDir() {
		jsonError(w, http.StatusBadRequest, "bu bir dizin")
		return
	}
	if info.Size() > maxEditSize {
		jsonError(w, http.StatusRequestEntityTooLarge, "dosya düzenleyici için çok büyük (2 MB sınırı); indirmeyi kullanın")
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "okunamadı: "+err.Error())
		return
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		jsonError(w, http.StatusUnsupportedMediaType, "ikili dosya düzenlenemez; indirmeyi kullanın")
		return
	}
	writeJSON(w, map[string]any{"path": path, "content": string(raw), "mode": info.Mode().String()})
}

func (s *Server) handleFileDownload(w http.ResponseWriter, r *http.Request) {
	path, ok := requireAbsPath(w, r.URL.Query().Get("path"))
	if !ok {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		jsonError(w, http.StatusNotFound, "dosya açılamadı: "+err.Error())
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		jsonError(w, http.StatusBadRequest, "geçerli bir dosya değil")
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(path)+`"`)
	http.ServeContent(w, r, filepath.Base(path), info.ModTime(), f)
}

func (s *Server) handleFileWrite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	path, ok := requireAbsPath(w, req.Path)
	if !ok {
		return
	}
	// Mevcut dosyanın izinleri korunur; yeni dosya 0644 açılır.
	perm := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	if err := os.WriteFile(path, []byte(req.Content), perm); err != nil {
		jsonError(w, http.StatusInternalServerError, "yazılamadı: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleFileMkdir(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	path, ok := requireAbsPath(w, req.Path)
	if !ok {
		return
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		jsonError(w, http.StatusInternalServerError, "dizin oluşturulamadı: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleFileRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	from, ok := requireAbsPath(w, req.From)
	if !ok {
		return
	}
	to, ok := requireAbsPath(w, req.To)
	if !ok {
		return
	}
	if _, err := os.Lstat(to); err == nil {
		jsonError(w, http.StatusConflict, "hedef zaten var")
		return
	}
	if err := os.Rename(from, to); err != nil {
		jsonError(w, http.StatusInternalServerError, "taşınamadı: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleFileDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	path, ok := requireAbsPath(w, req.Path)
	if !ok {
		return
	}
	if filepath.Clean(path) == "/" {
		jsonError(w, http.StatusBadRequest, "kök dizin silinemez")
		return
	}
	if err := os.RemoveAll(path); err != nil {
		jsonError(w, http.StatusInternalServerError, "silinemedi: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		jsonError(w, http.StatusBadRequest, "yükleme çözülemedi: "+err.Error())
		return
	}
	dir, ok := requireAbsPath(w, r.FormValue("path"))
	if !ok {
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		jsonError(w, http.StatusBadRequest, "dosya alanı eksik")
		return
	}
	defer file.Close()

	name := filepath.Base(header.Filename)
	if name == "." || name == "/" || name == "" {
		jsonError(w, http.StatusBadRequest, "geçersiz dosya adı")
		return
	}
	dst, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "dosya oluşturulamadı: "+err.Error())
		return
	}
	defer dst.Close()
	if _, err := io.Copy(dst, file); err != nil {
		jsonError(w, http.StatusInternalServerError, "yazılamadı: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true, "name": name})
}
