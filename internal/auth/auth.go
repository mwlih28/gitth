// Package auth; parola özetleme (PBKDF2), oturum yönetimi ve giriş
// denemelerine karşı hız sınırlama içerir. Harici bağımlılık kullanmaz.
package auth

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	pbkdf2Iterations = 210_000
	saltLen          = 16
	keyLen           = 32
	SessionTTL       = 7 * 24 * time.Hour
)

// HashPassword, "pbkdf2-sha256$iter$salt$key" biçiminde kendine yeten bir özet üretir.
func HashPassword(password string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, keyLen)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s",
		pbkdf2Iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword, sabit zamanlı karşılaştırma ile parolayı doğrular.
func VerifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iter, len(want))
	if err != nil {
		return false
	}
	return hmac.Equal(got, want)
}

type session struct {
	user    string
	expires time.Time
}

// Sessions, bellek içi oturum deposudur; panel yeniden başlarsa
// kullanıcıların tekrar giriş yapması gerekir.
type Sessions struct {
	mu sync.Mutex
	m  map[string]*session
}

func NewSessions() *Sessions {
	s := &Sessions{m: make(map[string]*session)}
	go s.sweep()
	return s
}

func (s *Sessions) sweep() {
	for range time.Tick(10 * time.Minute) {
		now := time.Now()
		s.mu.Lock()
		for tok, sess := range s.m {
			if now.After(sess.expires) {
				delete(s.m, tok)
			}
		}
		s.mu.Unlock()
	}
}

// Create yeni bir oturum açar ve çerezde saklanacak belirteci döner.
func (s *Sessions) Create(user string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(raw)
	s.mu.Lock()
	s.m[tok] = &session{user: user, expires: time.Now().Add(SessionTTL)}
	s.mu.Unlock()
	return tok, nil
}

// Get, belirteç geçerliyse kullanıcıyı döner ve süreyi kaydırır.
func (s *Sessions) Get(token string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.m[token]
	if !ok || time.Now().After(sess.expires) {
		return "", false
	}
	sess.expires = time.Now().Add(SessionTTL)
	return sess.user, true
}

// Delete oturumu kapatır.
func (s *Sessions) Delete(token string) {
	s.mu.Lock()
	delete(s.m, token)
	s.mu.Unlock()
}

// DeleteAll, tüm oturumları düşürür (parola değişince çağrılır).
func (s *Sessions) DeleteAll() {
	s.mu.Lock()
	s.m = make(map[string]*session)
	s.mu.Unlock()
}

// RateLimiter, IP başına kayan pencerede giriş denemesi sınırlar.
type RateLimiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
	max      int
	window   time.Duration
}

func NewRateLimiter(max int, window time.Duration) *RateLimiter {
	return &RateLimiter{attempts: make(map[string][]time.Time), max: max, window: window}
}

// Allow, ip için yeni bir denemeye izin verilip verilmediğini söyler ve denemeyi kaydeder.
func (r *RateLimiter) Allow(ip string) bool {
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	kept := r.attempts[ip][:0]
	for _, t := range r.attempts[ip] {
		if now.Sub(t) < r.window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= r.max {
		r.attempts[ip] = kept
		return false
	}
	r.attempts[ip] = append(kept, now)
	return true
}
