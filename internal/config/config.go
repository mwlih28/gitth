// Package config, Kaptan'ın diskte tuttuğu tek yapılandırma dosyasını yönetir.
// Dosya JSON'dur ve panel çalışırken (ör. parola değişince) yeniden yazılır.
package config

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Config, data dizinindeki config.json'un içeriğidir.
type Config struct {
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash"`
}

// Manager, config.json'a eşzamanlı erişimi güvenli kılar.
type Manager struct {
	path string
	mu   sync.Mutex
	c    Config
}

// passwordAlphabet: 0/O, 1/l/I gibi karıştırılan karakterler bilerek yok.
const passwordAlphabet = "abcdefghjkmnpqrstuvwxyzACDEFGHJKLMNPQRSTUVWXYZ23456789"

// GeneratePassword, ilk kurulumda konsola yazdırılan admin parolasını üretir.
func GeneratePassword(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	out := make([]byte, n)
	for i, b := range buf {
		out[i] = passwordAlphabet[int(b)%len(passwordAlphabet)]
	}
	return string(out), nil
}

// Load, dataDir içindeki config.json'u okur. Dosya yoksa firstRun=true döner;
// çağıran taraf kullanıcıyı oluşturup Save ile yazmalıdır.
func Load(dataDir string) (m *Manager, firstRun bool, err error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, false, fmt.Errorf("veri dizini oluşturulamadı: %w", err)
	}
	m = &Manager{path: filepath.Join(dataDir, "config.json")}
	raw, err := os.ReadFile(m.path)
	if os.IsNotExist(err) {
		return m, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	if err := json.Unmarshal(raw, &m.c); err != nil {
		return nil, false, fmt.Errorf("config.json bozuk: %w", err)
	}
	return m, false, nil
}

// Get, yapılandırmanın bir kopyasını döner.
func (m *Manager) Get() Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.c
}

// Set, yapılandırmayı günceller ve diske yazar.
func (m *Manager) Set(c Config) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.c = c
	raw, err := json.MarshalIndent(m.c, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.path)
}
