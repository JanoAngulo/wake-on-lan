package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
)

// SecretStore mirrors SecretStore.kt: raw 32-byte secret in secret.bin, no
// encryption envelope (NTFS ACL via icacls on Windows is the only
// protection), cache-once load returning a defensive copy each call.
type SecretStore struct {
	dir string

	mu     sync.Mutex
	cached []byte
	loaded bool
}

func NewSecretStore(dir string) *SecretStore { return &SecretStore{dir: dir} }

func (s *SecretStore) file() string { return filepath.Join(s.dir, "secret.bin") }

func (s *SecretStore) Save(secret []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(s.file(), secret, 0o600); err != nil {
		return err
	}
	restrictToCurrentUser(s.file()) // exit code ignored, like Kotlin
	s.cached = append([]byte(nil), secret...)
	s.loaded = true
	return nil
}

func (s *SecretStore) Load() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loaded {
		s.loaded = true
		data, err := os.ReadFile(s.file())
		if err == nil {
			s.cached = data
		}
	}
	if s.cached == nil {
		return nil
	}
	return append([]byte(nil), s.cached...)
}

func (s *SecretStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cached = nil
	s.loaded = true
	err := os.Remove(s.file())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// KeyProtector abstracts DPAPI (production) vs a fake (tests).
type KeyProtector interface {
	Protect(plain []byte) ([]byte, error)
	// Unprotect returns nil when the blob cannot be opened on this PC.
	Unprotect(blob []byte) []byte
}

// SignInKeyStore mirrors SignInKeyStore.kt: DPAPI machine-scope blob of
// signInKey(secret) in signin.key; the directory is installer-owned and is
// NEVER created here. load() re-reads the file on every call (no cache).
// isTrusted is the installer-folder gate; tests inject a fake.
type SignInKeyStore struct {
	dir       string
	protector KeyProtector
	isTrusted func(dir string) bool
}

func NewSignInKeyStore(dir string, protector KeyProtector) *SignInKeyStore {
	return &SignInKeyStore{dir: dir, protector: protector, isTrusted: IsInstallerFolder}
}

func (s *SignInKeyStore) file() string { return filepath.Join(s.dir, "signin.key") }

func (s *SignInKeyStore) Load() []byte {
	if !s.isTrusted(s.dir) {
		return nil
	}
	data, err := os.ReadFile(s.file())
	if err != nil {
		return nil
	}
	return s.protector.Unprotect(data)
}

func (s *SignInKeyStore) Save(key []byte) bool {
	info, err := os.Stat(s.dir)
	if err != nil || !info.IsDir() {
		return false
	}
	if !s.isTrusted(s.dir) {
		return false
	}
	if cur := s.Load(); cur != nil && equalBytes(cur, key) {
		return true // no rewrite; mtime unchanged
	}
	blob, err := s.protector.Protect(key)
	if err != nil {
		return false
	}
	if err := os.WriteFile(s.file(), blob, 0o600); err != nil {
		return false
	}
	return true
}

func (s *SignInKeyStore) Clear() {
	_ = os.Remove(s.file())
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// SyncSignInKey mirrors syncSignInKey: nil secret clears, else saves the
// derived sign-in key. A false save (sign-in not installed) is silent.
func SyncSignInKey(secret []byte, keys *SignInKeyStore) {
	if secret == nil {
		keys.Clear()
		return
	}
	keys.Save(SignInKey(secret))
}

// --- Agent config (theme persistence) ---

type AgentConfig struct {
	ThemeID string `json:"themeId"`
}

// ThemeStore persists the agent-local theme choice next to the log/lock
// files. Unknown ids fall back to dusk via ThemeByID.
type ThemeStore struct {
	dir string

	mu    sync.RWMutex
	theme Palette
}

func NewThemeStore(dir string) *ThemeStore {
	ts := &ThemeStore{dir: dir, theme: ThemeByID(DefaultThemeID)}
	ts.load()
	return ts
}

func (t *ThemeStore) file() string { return filepath.Join(t.dir, "agent-config.json") }

func (t *ThemeStore) load() {
	data, err := os.ReadFile(t.file())
	if err != nil {
		return
	}
	var cfg AgentConfig
	if err := json.Unmarshal(data, &cfg); err == nil && cfg.ThemeID != "" {
		t.theme = ThemeByID(cfg.ThemeID)
	}
}

func (t *ThemeStore) Palette() Palette {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.theme
}

func (t *ThemeStore) SetTheme(id string) Palette {
	p := ThemeByID(id)
	t.mu.Lock()
	t.theme = p
	t.mu.Unlock()
	_ = os.MkdirAll(t.dir, 0o755)
	data, _ := json.Marshal(AgentConfig{ThemeID: p.ID})
	_ = os.WriteFile(t.file(), data, 0o600)
	return p
}

// --- logging ---

// Logger appends "<LocalDateTime> <msg>" lines to a file and mirrors to
// stderr (the Go agent is a console agent; the Kotlin tray agent is not).
type Logger struct {
	mu sync.Mutex
	f  *os.File
	w  io.Writer
}

func NewLogger(path string) *Logger {
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return &Logger{w: os.Stderr}
	}
	return &Logger{f: f, w: os.Stderr}
}

func (l *Logger) Log(msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	line := localTimestamp() + " " + msg + "\n"
	if l.f != nil {
		_, _ = l.f.WriteString(line)
	}
	if l.w != nil {
		_, _ = io.WriteString(l.w, line)
	}
}

func (l *Logger) Close() {
	if l.f != nil {
		_ = l.f.Close()
	}
}
