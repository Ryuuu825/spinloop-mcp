package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultBaseURL    = "http://localhost:11434/v1"
	DefaultAPIKey     = "local"
	DefaultModel      = "qwen4-35b-a3b"
	DefaultEmbedModel = "qwen3-embedding-8b"
	DefaultTimeout    = 120
	DefaultPort       = 7432
)

var fileKeys = []string{
	"SPINLOOP_BASE_URL",
	"SPINLOOP_API_KEY",
	"SPINLOOP_MODEL",
	"SPINLOOP_EXPLAIN_MODEL",
	"SPINLOOP_REVISE_MODEL",
	"SPINLOOP_EMBED_MODEL",
	"SPINLOOP_TIMEOUT",
	"SPINLOOP_PORT",
	"CF_ACCESS_CLIENT_ID",
	"CF_ACCESS_CLIENT_SECRET",
}

type Values struct {
	BaseURL      string
	APIKey       string
	Model        string
	ExplainModel string
	ReviseModel  string
	EmbedModel   string
	Timeout      time.Duration
	Port         int
	CFID         string
	CFSecret     string
}

type Store struct {
	mu   sync.RWMutex
	vals Values
	path string
}

func Load() *Store {
	fileVals := map[string]string{}
	for _, path := range searchPaths() {
		mergeFile(fileVals, path)
	}

	store := &Store{path: UserFile()}
	store.vals = valuesFrom(fileVals)
	return store
}

func UserFile() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ".env"
	}
	return filepath.Join(home, ".config", "spinloop", ".env")
}

func (s *Store) Get() Values {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.vals
}

func (s *Store) Path() string {
	return s.path
}

func (s *Store) Save(next Values) error {
	if strings.TrimSpace(next.BaseURL) == "" {
		next.BaseURL = DefaultBaseURL
	}
	if strings.TrimSpace(next.APIKey) == "" {
		next.APIKey = s.Get().APIKey
	}
	if strings.TrimSpace(next.ExplainModel) == "" {
		next.ExplainModel = strings.TrimSpace(next.Model)
	}
	if strings.TrimSpace(next.ExplainModel) == "" {
		next.ExplainModel = DefaultModel
	}
	if strings.TrimSpace(next.ReviseModel) == "" {
		next.ReviseModel = next.ExplainModel
	}
	if strings.TrimSpace(next.EmbedModel) == "" {
		next.EmbedModel = DefaultEmbedModel
	}
	if next.Timeout <= 0 {
		next.Timeout = DefaultTimeout * time.Second
	}
	if next.Port <= 0 {
		next.Port = DefaultPort
	}
	next.BaseURL = strings.TrimRight(strings.TrimSpace(next.BaseURL), "/")
	next.APIKey = strings.TrimSpace(next.APIKey)
	next.ExplainModel = strings.TrimSpace(next.ExplainModel)
	next.ReviseModel = strings.TrimSpace(next.ReviseModel)
	next.EmbedModel = strings.TrimSpace(next.EmbedModel)
	next.Model = next.ExplainModel
	next.CFID = strings.TrimSpace(next.CFID)
	next.CFSecret = strings.TrimSpace(next.CFSecret)

	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	body := strings.Join([]string{
		"# Spinloop local settings. Process environment variables override this file on startup.",
		"SPINLOOP_BASE_URL=" + quote(next.BaseURL),
		"SPINLOOP_API_KEY=" + quote(next.APIKey),
		"SPINLOOP_MODEL=" + quote(next.Model),
		"SPINLOOP_EXPLAIN_MODEL=" + quote(next.ExplainModel),
		"SPINLOOP_REVISE_MODEL=" + quote(next.ReviseModel),
		"SPINLOOP_EMBED_MODEL=" + quote(next.EmbedModel),
		"SPINLOOP_TIMEOUT=" + strconv.Itoa(int(next.Timeout.Seconds())),
		"SPINLOOP_PORT=" + strconv.Itoa(next.Port),
		"CF_ACCESS_CLIENT_ID=" + quote(next.CFID),
		"CF_ACCESS_CLIENT_SECRET=" + quote(next.CFSecret),
		"",
	}, "\n")
	if err := os.WriteFile(s.path, []byte(body), 0o600); err != nil {
		return err
	}

	s.mu.Lock()
	s.vals = next
	s.mu.Unlock()
	return nil
}

func searchPaths() []string {
	var paths []string
	paths = append(paths, UserFile())
	if exe, err := os.Executable(); err == nil {
		paths = append(paths, filepath.Join(filepath.Dir(exe), ".env"))
	}
	if cwd, err := os.Getwd(); err == nil {
		paths = append(paths, filepath.Join(cwd, ".env"))
	}
	if custom := strings.TrimSpace(os.Getenv("SPINLOOP_ENV")); custom != "" {
		paths = append(paths, custom)
	}
	return paths
}

func mergeFile(dst map[string]string, path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		key, value, ok := parseLine(scanner.Text())
		if ok {
			dst[key] = value
		}
	}
}

func parseLine(line string) (string, string, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	line = strings.TrimPrefix(line, "export ")
	key, value, ok := strings.Cut(line, "=")
	if !ok {
		return "", "", false
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return "", "", false
	}
	value = strings.TrimSpace(value)
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
			value = value[1 : len(value)-1]
		}
	}
	return key, value, true
}

func valuesFrom(fileVals map[string]string) Values {
	get := func(key, fallback string) string {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
		if v := strings.TrimSpace(fileVals[key]); v != "" {
			return v
		}
		return fallback
	}

	timeout := DefaultTimeout
	if raw := get("SPINLOOP_TIMEOUT", strconv.Itoa(DefaultTimeout)); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			timeout = n
		}
	}
	port := DefaultPort
	if raw := get("SPINLOOP_PORT", strconv.Itoa(DefaultPort)); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			port = n
		}
	}

	model := get("SPINLOOP_MODEL", DefaultModel)
	explain := get("SPINLOOP_EXPLAIN_MODEL", model)
	revise := get("SPINLOOP_REVISE_MODEL", model)
	embed := get("SPINLOOP_EMBED_MODEL", DefaultEmbedModel)
	return Values{
		BaseURL:      strings.TrimRight(get("SPINLOOP_BASE_URL", DefaultBaseURL), "/"),
		APIKey:       get("SPINLOOP_API_KEY", DefaultAPIKey),
		Model:        explain,
		ExplainModel: explain,
		ReviseModel:  revise,
		EmbedModel:   embed,
		Timeout:      time.Duration(timeout) * time.Second,
		Port:         port,
		CFID:         get("CF_ACCESS_CLIENT_ID", ""),
		CFSecret:     get("CF_ACCESS_CLIENT_SECRET", ""),
	}
}

func quote(value string) string {
	if value == "" || strings.ContainsAny(value, " \t#\"'") {
		return strconv.Quote(value)
	}
	return value
}

func MaskSecret(value string) string {
	if value == "" {
		return ""
	}
	if len(value) <= 4 {
		return "••••"
	}
	return "••••" + value[len(value)-4:]
}

func (v Values) TimeoutSeconds() int {
	secs := int(v.Timeout.Seconds())
	if secs <= 0 {
		return DefaultTimeout
	}
	return secs
}

func KnownKeys() []string {
	out := make([]string, len(fileKeys))
	copy(out, fileKeys)
	return out
}

func FormatLoadHint(store *Store) string {
	return fmt.Sprintf("settings file: %s", store.Path())
}
