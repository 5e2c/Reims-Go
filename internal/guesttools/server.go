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

	"golang.org/x/net/webdav"
)

const (
	DefaultPort       = 19847
	MaxPort           = 19860
	MaxClipboardBytes = 16 << 20  // 16 MiB (supports Retina PNG screenshots)
	MaxUploadBytes    = 256 << 20 // 256 MiB
	MaxSharedFiles    = 2000
	MaxSharedDepth    = 8
	MaxLongPollSec    = 25
	ConfigFileName    = ".reims-go-tools.json"
)

// ClipKind identifies the format carried in a clipboard payload.
type ClipKind string

const (
	ClipEmpty ClipKind = ""
	ClipText  ClipKind = "text"
	ClipPNG   ClipKind = "png"
)

// ClipPayload holds a single clipboard item (either UTF-8 text or PNG bytes).
type ClipPayload struct {
	Kind ClipKind
	Data []byte
}

// Clipboard abstracts host OS clipboard reads/writes for testing.
type Clipboard interface {
	ReadText() (string, error)
	WriteText(text string) error
	Read() (ClipPayload, error)
	WritePNG(pngBytes []byte) error
	SequenceNumber() uint32
}

// VMConfig is persisted per VM in <vmDir>/.reims-go-tools.json (0600) so the
// guest's Bearer token survives reims-go restarts without reinstalling Guest Tools.
type VMConfig struct {
	VMName       string `json:"vm_name"`
	Token        string `json:"token"`
	Port         int    `json:"port"`
	SharedDir    string `json:"shared_dir"`
	PreventSleep bool   `json:"prevent_sleep"`
}

// GuestStatus summarizes live Guest Tools 2.0 connection and capability state.
type GuestStatus struct {
	Connected    bool      `json:"connected"`
	MountMode    string    `json:"mount_mode,omitempty"` // "webdav" | "sync"
	PreventSleep bool      `json:"prevent_sleep"`
	SleepActive  bool      `json:"sleep_active"`
	AgentVersion int       `json:"agent_version,omitempty"`
	LastSeen     time.Time `json:"last_seen,omitempty"`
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
		VMName:       vmName,
		Token:        hex.EncodeToString(raw[:]),
		Port:         port,
		SharedDir:    sharedDir,
		PreventSleep: true,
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
	name         string
	token        string
	sharedDir    string
	preventSleep bool
	mountMode    string
	sleepActive  bool
	agentVersion int
	lastSeen     time.Time
}

// Server serves the token-authenticated host ↔ guest bridge over 127.0.0.1
// (reachable from QEMU SLIRP guests as http://10.0.2.2:<port>).
type Server struct {
	mu          sync.RWMutex
	clip        Clipboard
	vms         map[string]*registeredVM // keyed by VM name
	davHandlers map[string]*webdav.Handler
	davRoots    map[string]string
	port        int
	listener    net.Listener
	httpSrv     *http.Server
	watchCancel context.CancelFunc
	clipNotify  chan struct{}
}

// NewServer constructs a Guest Tools HTTP bridge. Pass nil for clip to use the
// host OS clipboard.
func NewServer(clip Clipboard) *Server {
	if clip == nil {
		clip = &OSClipboard{}
	}
	return &Server{
		clip:        clip,
		vms:         make(map[string]*registeredVM),
		davHandlers: make(map[string]*webdav.Handler),
		davRoots:    make(map[string]string),
		clipNotify:  make(chan struct{}),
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
	mux.HandleFunc("/v1/config", s.handleConfig)
	mux.HandleFunc("/v1/status", s.handleStatus)
	mux.HandleFunc("/v1/clipboard", s.handleClipboard)
	mux.HandleFunc("/v1/files", s.handleListFiles)
	mux.HandleFunc("/v1/file", s.handleFile)
	mux.HandleFunc("/dav/", s.handleWebDAV)
	s.httpSrv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	watchCtx, watchCancel := context.WithCancel(context.Background())
	s.watchCancel = watchCancel
	go s.watchClipboardLoop(watchCtx)
	go func() {
		_ = s.httpSrv.Serve(ln)
	}()
	return s.port, nil
}

func (s *Server) watchClipboardLoop(ctx context.Context) {
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	lastSeq := s.clip.SequenceNumber()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			seq := s.clip.SequenceNumber()
			if seq != lastSeq {
				lastSeq = seq
				s.broadcastClipChange()
			}
		}
	}
}

func (s *Server) clipNotifyChan() <-chan struct{} {
	s.mu.RLock()
	ch := s.clipNotify
	s.mu.RUnlock()
	return ch
}

func (s *Server) broadcastClipChange() {
	s.mu.Lock()
	old := s.clipNotify
	s.clipNotify = make(chan struct{})
	s.mu.Unlock()
	if old != nil {
		close(old)
	}
}

// NotifyClipboardChanged explicitly wakes any pending long-poll clipboard waiters.
func (s *Server) NotifyClipboardChanged() {
	s.broadcastClipChange()
}

func (s *Server) Port() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.port
}

func (s *Server) Close(ctx context.Context) error {
	s.mu.Lock()
	srv := s.httpSrv
	cancel := s.watchCancel
	s.httpSrv = nil
	s.listener = nil
	s.watchCancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.broadcastClipChange()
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
	var mountMode string
	var sleepActive bool
	var agentVersion int
	if prev != nil {
		lastSeen = prev.lastSeen
		mountMode = prev.mountMode
		sleepActive = prev.sleepActive
		agentVersion = prev.agentVersion
	}
	s.vms[cfg.VMName] = &registeredVM{
		name:         cfg.VMName,
		token:        cfg.Token,
		sharedDir:    cfg.SharedDir,
		preventSleep: cfg.PreventSleep,
		mountMode:    mountMode,
		sleepActive:  sleepActive,
		agentVersion: agentVersion,
		lastSeen:     lastSeen,
	}
	s.mu.Unlock()
}

// SetPreventSleep updates the desired prevent-sleep state for a registered VM.
func (s *Server) SetPreventSleep(vmName string, enabled bool) {
	s.mu.Lock()
	if vm := s.vms[vmName]; vm != nil {
		vm.preventSleep = enabled
	}
	s.mu.Unlock()
}

// IsConnected reports whether the guest agent has authenticated within maxAge.
func (s *Server) IsConnected(vmName string, maxAge time.Duration) bool {
	return s.Status(vmName, maxAge).Connected
}

// Status returns the live connection, mount mode, and prevent-sleep status of vmName.
func (s *Server) Status(vmName string, maxAge time.Duration) GuestStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	vm := s.vms[vmName]
	if vm == nil {
		return GuestStatus{}
	}
	connected := !vm.lastSeen.IsZero() && time.Since(vm.lastSeen) <= maxAge
	return GuestStatus{
		Connected:    connected,
		MountMode:    vm.mountMode,
		PreventSleep: vm.preventSleep,
		SleepActive:  connected && vm.sleepActive,
		AgentVersion: vm.agentVersion,
		LastSeen:     vm.lastSeen,
	}
}

func (s *Server) touchLastSeen(vmName string) {
	s.mu.Lock()
	if vm := s.vms[vmName]; vm != nil {
		vm.lastSeen = time.Now()
	}
	s.mu.Unlock()
}

func (s *Server) authenticate(r *http.Request) *registeredVM {
	var tok string
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	const bearerPrefix = "Bearer "
	if strings.HasPrefix(auth, bearerPrefix) {
		tok = strings.TrimSpace(auth[len(bearerPrefix):])
	} else if _, pass, ok := r.BasicAuth(); ok {
		tok = strings.TrimSpace(pass)
	}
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

func payloadHash(p ClipPayload) string {
	switch p.Kind {
	case ClipPNG:
		h := sha256.New()
		h.Write([]byte("png:"))
		h.Write(p.Data)
		return hex.EncodeToString(h.Sum(nil))
	case ClipText:
		return textHash(string(p.Data))
	default:
		return textHash("")
	}
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	vm := s.authenticate(r)
	if vm == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":           true,
		"vm":           vm.name,
		"version":      2,
		"capabilities": []string{"clipboard-text", "clipboard-png", "clipboard-longpoll", "webdav", "prevent-sleep"},
	})
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	vm := s.authenticate(r)
	if vm == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"vm":            vm.name,
		"prevent_sleep": vm.preventSleep,
		"webdav_path":   "/dav/" + vm.name + "/",
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	vm := s.authenticate(r)
	if vm == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		MountMode    string `json:"mount_mode"`
		SleepActive  bool   `json:"sleep_active"`
		AgentVersion int    `json:"agent_version"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.MountMode))
	if mode != "webdav" && mode != "sync" {
		mode = ""
	}
	s.mu.Lock()
	if cur := s.vms[vm.name]; cur != nil {
		if mode != "" {
			cur.mountMode = mode
		}
		cur.sleepActive = req.SleepActive
		if req.AgentVersion > 0 {
			cur.agentVersion = req.AgentVersion
		}
		cur.lastSeen = time.Now()
	}
	s.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

func (s *Server) readClipboardPayload(acceptImage bool) (ClipPayload, error) {
	if acceptImage {
		return s.clip.Read()
	}
	text, err := s.clip.ReadText()
	if err != nil {
		return ClipPayload{}, err
	}
	return ClipPayload{Kind: ClipText, Data: []byte(text)}, nil
}

func (s *Server) handleClipboard(w http.ResponseWriter, r *http.Request) {
	vm := s.authenticate(r)
	if vm == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodGet:
		acceptImage := strings.EqualFold(r.URL.Query().Get("accept"), "image") ||
			strings.Contains(strings.ToLower(r.Header.Get("Accept")), "image/png")
		since := r.URL.Query().Get("since")
		waitSec := 0
		if rawWait := r.URL.Query().Get("wait"); rawWait != "" {
			if n, err := strconv.Atoi(rawWait); err == nil && n > 0 {
				if n > MaxLongPollSec {
					n = MaxLongPollSec
				}
				waitSec = n
			}
		}

		deadline := time.Now().Add(time.Duration(waitSec) * time.Second)
		for {
			payload, err := s.readClipboardPayload(acceptImage)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			h := payloadHash(payload)
			if since == "" || since != h {
				s.touchLastSeen(vm.name)
				w.Header().Set("X-Clip-Hash", h)
				if payload.Kind == ClipPNG {
					w.Header().Set("X-Clip-Kind", string(ClipPNG))
					w.Header().Set("Content-Type", "image/png")
					_, _ = w.Write(payload.Data)
				} else {
					w.Header().Set("X-Clip-Kind", string(ClipText))
					w.Header().Set("Content-Type", "text/plain; charset=utf-8")
					_, _ = w.Write(payload.Data)
				}
				return
			}
			if waitSec <= 0 {
				w.Header().Set("X-Clip-Hash", h)
				w.Header().Set("X-Clip-Kind", string(payload.Kind))
				w.WriteHeader(http.StatusNotModified)
				return
			}
			rem := time.Until(deadline)
			if rem <= 0 {
				s.touchLastSeen(vm.name)
				w.Header().Set("X-Clip-Hash", h)
				w.Header().Set("X-Clip-Kind", string(payload.Kind))
				w.WriteHeader(http.StatusNotModified)
				return
			}
			ch := s.clipNotifyChan()
			timer := time.NewTimer(rem)
			select {
			case <-ch:
				timer.Stop()
			case <-timer.C:
				s.touchLastSeen(vm.name)
				w.Header().Set("X-Clip-Hash", h)
				w.Header().Set("X-Clip-Kind", string(payload.Kind))
				w.WriteHeader(http.StatusNotModified)
				return
			case <-r.Context().Done():
				timer.Stop()
				return
			}
		}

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
		ct := strings.ToLower(r.Header.Get("Content-Type"))
		if strings.Contains(ct, "image/png") {
			if !IsPNG(body) {
				http.Error(w, "clipboard payload must be a valid PNG", http.StatusBadRequest)
				return
			}
			h := payloadHash(ClipPayload{Kind: ClipPNG, Data: body})
			if cur, err := s.clip.Read(); err != nil || payloadHash(cur) != h {
				if err := s.clip.WritePNG(body); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				s.broadcastClipChange()
			}
			w.Header().Set("X-Clip-Kind", string(ClipPNG))
			w.Header().Set("X-Clip-Hash", h)
			w.WriteHeader(http.StatusOK)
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
			s.broadcastClipChange()
		}
		w.Header().Set("X-Clip-Kind", string(ClipText))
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
