package guesttools

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	DefaultPort       = 19847
	MaxPort           = 19860
	MaxClipboardBytes = 4 << 20   // 4 MiB
	MaxUploadBytes    = 256 << 20 // 256 MiB
	MaxSharedFiles    = 2000
	MaxSharedDepth    = 8
	ConfigFileName    = ".reims-go-tools.json"
)

// Clipboard abstracts host OS clipboard reads/writes for testing.
type Clipboard interface {
	ReadText() (string, error)
	WriteText(text string) error
}

// VMConfig is persisted per VM in <vmDir>/.reims-go-tools.json (0600) so the
// guest's Bearer token survives reims-go restarts without reinstalling Guest Tools.
type VMConfig struct {
	VMName    string `json:"vm_name"`
	Token     string `json:"token"`
	Port      int    `json:"port"`
	SharedDir string `json:"shared_dir"`
}

// LoadOrCreateVMConfig loads an existing per-VM Guest Tools config or generates
// a fresh 256-bit cryptographically random Bearer token.
func LoadOrCreateVMConfig(vmDir, vmName, sharedDir string, port int) (VMConfig, error) {
	cfgPath := filepath.Join(vmDir, ConfigFileName)
	var cfg VMConfig
	if b, err := os.ReadFile(cfgPath); err == nil {
		if json.Unmarshal(b, &cfg) == nil && len(cfg.Token) >= 32 {
			cfg.VMName = vmName
			if sharedDir != "" {
				cfg.SharedDir = sharedDir
			}
			if port > 0 {
				cfg.Port = port
			}
			_ = SaveVMConfig(vmDir, cfg)
			return cfg, nil
		}
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return VMConfig{}, fmt.Errorf("generate guest tools token: %w", err)
	}
	if port <= 0 {
		port = DefaultPort
	}
	cfg = VMConfig{
		VMName:    vmName,
		Token:     hex.EncodeToString(raw[:]),
		Port:      port,
		SharedDir: sharedDir,
	}
	if err := SaveVMConfig(vmDir, cfg); err != nil {
		return VMConfig{}, err
	}
	return cfg, nil
}

// ReadVMConfig returns the saved Guest Tools config for a VM if configured.
func ReadVMConfig(vmDir string) (VMConfig, bool) {
	if vmDir == "" {
		return VMConfig{}, false
	}
	b, err := os.ReadFile(filepath.Join(vmDir, ConfigFileName))
	if err != nil {
		return VMConfig{}, false
	}
	var cfg VMConfig
	if json.Unmarshal(b, &cfg) != nil || len(cfg.Token) < 32 {
		return VMConfig{}, false
	}
	return cfg, true
}

// SaveVMConfig persists cfg with restricted permissions.
func SaveVMConfig(vmDir string, cfg VMConfig) error {
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(vmDir, ConfigFileName), b, 0o600)
}

type registeredVM struct {
	name      string
	token     string
	sharedDir string
	lastSeen  time.Time
}

// Server serves the token-authenticated host ↔ guest bridge over 127.0.0.1
// (reachable from QEMU SLIRP guests as http://10.0.2.2:<port>).
type Server struct {
	mu       sync.RWMutex
	clip     Clipboard
	vms      map[string]*registeredVM // keyed by VM name
	port     int
	listener net.Listener
	httpSrv  *http.Server
}

// NewServer constructs a Guest Tools HTTP bridge. Pass nil for clip to use the
// host OS clipboard.
func NewServer(clip Clipboard) *Server {
	if clip == nil {
		clip = &OSClipboard{}
	}
	return &Server{
		clip: clip,
		vms:  make(map[string]*registeredVM),
	}
}

// Start binds the bridge on 127.0.0.1 starting from preferredPort (default
// 19847..19860, or ephemeral 0 when preferredPort == -1 for tests).
func (s *Server) Start(preferredPort int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener != nil {
		return s.port, nil
	}
	var ln net.Listener
	var err error
	if preferredPort < 0 {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	} else {
		start := preferredPort
		if start == 0 {
			start = DefaultPort
		}
		for p := start; p <= MaxPort; p++ {
			ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
			if err == nil {
				break
			}
		}
		if ln == nil {
			ln, err = net.Listen("tcp", "127.0.0.1:0")
		}
	}
	if err != nil {
		return 0, fmt.Errorf("listen guest tools server: %w", err)
	}
	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		_ = ln.Close()
		return 0, errors.New("unexpected listener addr")
	}
	s.listener = ln
	s.port = tcpAddr.Port
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/ping", s.handlePing)
	mux.HandleFunc("/v1/clipboard", s.handleClipboard)
	mux.HandleFunc("/v1/files", s.handleListFiles)
	mux.HandleFunc("/v1/file", s.handleFile)
	s.httpSrv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = s.httpSrv.Serve(ln)
	}()
	return s.port, nil
}

func (s *Server) Port() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.port
}

func (s *Server) Close(ctx context.Context) error {
	s.mu.Lock()
	srv := s.httpSrv
	s.httpSrv = nil
	s.listener = nil
	s.mu.Unlock()
	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}

// RegisterVM registers or updates a VM's Bearer token and shared directory.
func (s *Server) RegisterVM(cfg VMConfig) {
	if cfg.VMName == "" || cfg.Token == "" {
		return
	}
	if cfg.SharedDir != "" {
		_ = os.MkdirAll(cfg.SharedDir, 0o755)
	}
	s.mu.Lock()
	prev := s.vms[cfg.VMName]
	var lastSeen time.Time
	if prev != nil {
		lastSeen = prev.lastSeen
	}
	s.vms[cfg.VMName] = &registeredVM{
		name:      cfg.VMName,
		token:     cfg.Token,
		sharedDir: cfg.SharedDir,
		lastSeen:  lastSeen,
	}
	s.mu.Unlock()
}

// IsConnected reports whether the guest agent has authenticated within maxAge.
func (s *Server) IsConnected(vmName string, maxAge time.Duration) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	vm := s.vms[vmName]
	if vm == nil || vm.lastSeen.IsZero() {
		return false
	}
	return time.Since(vm.lastSeen) <= maxAge
}

func (s *Server) authenticate(r *http.Request) *registeredVM {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	const prefix = "Bearer "
	if !strings.HasPrefix(auth, prefix) {
		return nil
	}
	tok := strings.TrimSpace(auth[len(prefix):])
	if tok == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, vm := range s.vms {
		if len(vm.token) == len(tok) && subtle.ConstantTimeCompare([]byte(vm.token), []byte(tok)) == 1 {
			vm.lastSeen = time.Now()
			cp := *vm
			return &cp
		}
	}
	return nil
}

func textHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	vm := s.authenticate(r)
	if vm == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "vm": vm.name})
}

func (s *Server) handleClipboard(w http.ResponseWriter, r *http.Request) {
	if s.authenticate(r) == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodGet:
		text, err := s.clip.ReadText()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		h := textHash(text)
		w.Header().Set("X-Clip-Hash", h)
		if r.URL.Query().Get("since") == h {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, text)
	case http.MethodPost, http.MethodPut:
		body, err := io.ReadAll(io.LimitReader(r.Body, MaxClipboardBytes+1))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(body) > MaxClipboardBytes {
			http.Error(w, "clipboard too large", http.StatusRequestEntityTooLarge)
			return
		}
		if !utf8.Valid(body) {
			http.Error(w, "clipboard payload must be valid UTF-8", http.StatusBadRequest)
			return
		}
		text := strings.ReplaceAll(string(body), "\r\n", "\n")
		h := textHash(text)
		if cur, err := s.clip.ReadText(); err != nil || textHash(cur) != h {
			if err := s.clip.WriteText(text); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		w.Header().Set("X-Clip-Hash", h)
		w.WriteHeader(http.StatusOK)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func isIgnoredSharedName(name string) bool {
	return name == "" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "._")
}

// resolveSharedPath validates a relative slash path and ensures the resulting
// path stays strictly inside rootDir (no .., absolute paths, drive letters, or
// symlink escapes).
func resolveSharedPath(rootDir, rel string) (string, error) {
	if rootDir == "" {
		return "", errors.New("shared directory not configured")
	}
	if strings.ContainsRune(rel, 0) || strings.Contains(rel, `\`) {
		return "", errors.New("invalid path")
	}
	trimmed := strings.TrimSpace(rel)
	if trimmed == "" || strings.HasPrefix(trimmed, "/") {
		return "", errors.New("invalid relative path")
	}
	for _, rawSeg := range strings.Split(trimmed, "/") {
		if rawSeg == ".." || rawSeg == "." {
			return "", errors.New("path traversal not allowed")
		}
	}
	clean := path.Clean("/" + trimmed)
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || clean == "." || strings.HasPrefix(clean, "..") {
		return "", errors.New("invalid relative path")
	}
	parts := strings.Split(clean, "/")
	if len(parts) > MaxSharedDepth {
		return "", errors.New("path too deep")
	}
	for _, seg := range parts {
		if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, `:\<>|"?*`) || isIgnoredSharedName(seg) {
			return "", errors.New("invalid path segment")
		}
	}
	rootAbs, err := filepath.Abs(rootDir)
	if err != nil {
		return "", err
	}
	full := filepath.Join(append([]string{rootAbs}, parts...)...)
	relBack, err := filepath.Rel(rootAbs, full)
	if err != nil || relBack == "." || strings.HasPrefix(relBack, "..") || filepath.IsAbs(relBack) {
		return "", errors.New("path escapes shared root")
	}
	return full, nil
}

func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request) {
	vm := s.authenticate(r)
	if vm == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if vm.sharedDir == "" {
		w.WriteHeader(http.StatusOK)
		return
	}
	if err := os.MkdirAll(vm.sharedDir, 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rootAbs, err := filepath.Abs(vm.sharedDir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	type entry struct {
		mtime int64
		size  int64
		rel   string
	}
	var list []entry
	_ = filepath.WalkDir(rootAbs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p == rootAbs {
			return nil
		}
		name := d.Name()
		if isIgnoredSharedName(name) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(rootAbs, p)
		if err != nil {
			return nil
		}
		slash := filepath.ToSlash(rel)
		if strings.Count(slash, "/")+1 > MaxSharedDepth {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > MaxUploadBytes {
			return nil
		}
		if len(list) >= MaxSharedFiles {
			return fs.SkipAll
		}
		list = append(list, entry{mtime: info.ModTime().Unix(), size: info.Size(), rel: slash})
		return nil
	})
	sort.Slice(list, func(i, j int) bool { return list[i].rel < list[j].rel })
	w.Header().Set("Content-Type", "text/tab-separated-values; charset=utf-8")
	for _, e := range list {
		_, _ = fmt.Fprintf(w, "%d\t%d\t%s\n", e.mtime, e.size, e.rel)
	}
}

func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	vm := s.authenticate(r)
	if vm == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	rel := r.URL.Query().Get("path")
	full, err := resolveSharedPath(vm.sharedDir, rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodGet:
		info, err := os.Lstat(full)
		if err != nil {
			if os.IsNotExist(err) {
				http.NotFound(w, r)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !info.Mode().IsRegular() {
			http.Error(w, "not a regular file", http.StatusBadRequest)
			return
		}
		f, err := os.Open(full)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer f.Close()
		w.Header().Set("X-File-Mtime", strconv.FormatInt(info.ModTime().Unix(), 10))
		w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = io.Copy(w, f)
	case http.MethodPut, http.MethodPost:
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		tmp, err := os.CreateTemp(filepath.Dir(full), ".reims-upload-*")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		tmpName := tmp.Name()
		n, copyErr := io.Copy(tmp, io.LimitReader(r.Body, MaxUploadBytes+1))
		closeErr := tmp.Close()
		if copyErr != nil || closeErr != nil || n > MaxUploadBytes {
			_ = os.Remove(tmpName)
			if n > MaxUploadBytes {
				http.Error(w, "file exceeds 256 MiB limit", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "write failed", http.StatusInternalServerError)
			return
		}
		if mtimeStr := r.URL.Query().Get("mtime"); mtimeStr != "" {
			if ts, perr := strconv.ParseInt(mtimeStr, 10, 64); perr == nil && ts > 0 {
				t := time.Unix(ts, 0)
				_ = os.Chtimes(tmpName, t, t)
			}
		}
		if err := os.Rename(tmpName, full); err != nil {
			_ = os.Remove(tmpName)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
