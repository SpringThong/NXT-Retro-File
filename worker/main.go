// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const version = "1.9"

//go:embed web.html
var webPage []byte

type Upload struct {
	Conflict    *FileConflict `json:"conflict,omitempty"`
	Policy      string        `json:"-"`
	BatchID     string        `json:"-"`
	entryLookup map[string]FolderEntry
	childLookup map[string]string
	Directory   bool          `json:"directory,omitempty"`
	Entries     []FolderEntry `json:"-"`
	ParentID    string        `json:"parent_id,omitempty"`
	Relative    string        `json:"relative,omitempty"`
	Root        string        `json:"root,omitempty"`
	ID          string        `json:"id"`
	Ticket      string        `json:"-"`
	Name        string        `json:"name"`
	Dest        string        `json:"dest"`
	Size        int64         `json:"size"`
	Offset      int64         `json:"offset"`
	State       string        `json:"state"`
	Error       string        `json:"error,omitempty"`
	Fingerprint string        `json:"fingerprint"`
	Busy        bool          `json:"-"`
	Updated     int64         `json:"updated"`
	SHA256      string        `json:"sha256,omitempty"`
}
type Session struct{ Expires time.Time }
type Server struct {
	otaMu                  sync.Mutex
	otaGate                sync.RWMutex
	ota                    OTAStatus
	otaAsset               githubAsset
	otaCancel              context.CancelFunc
	otaClient              *http.Client
	otaApplying            bool
	rom                    ROMProfile
	lastInstallTransaction string
	previews               map[string]*os.File
	plans                  map[string]*InstallPlan
	backups                []AppBackup
	backupLocations        map[string]string
	jobsDone               chan struct{}
	revision               int64
	scanRequest            chan struct{}
	root                   string
	rootFD                 *os.File
	data                   string
	appPath                string
	mu                     sync.Mutex
	fsMu                   sync.Mutex
	beforeFileCommit       func(string) // internal fault-injection seam; nil in production
	enabled                bool
	usbOnly                bool
	usbProbe               func() WiredStatus
	pin                    string
	token                  string
	localPort              int
	lanPort                int
	uploads                map[string]*Upload
	batchPolicies          map[string]string
	tasks                  []*Task
	trash                  []Trash
	sessions               map[string]Session
	attempts               map[string][]time.Time
	jobs                   chan *Task
	stop                   chan struct{}
	scan                   Scan
}

func validID(s string) bool {
	if len(s) != 48 {
		return false
	}
	_, e := hex.DecodeString(s)
	return e == nil
}
func randomID() string {
	b := make([]byte, 24)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func jsonBytes(v any) ([]byte, error) { return json.MarshalIndent(v, "", "  ") }
func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, e error) { http.Error(w, e.Error(), http.StatusBadRequest) }
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 32*1024)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		fail(w, errors.New("Yêu cầu JSON không hợp lệ"))
		return false
	}
	return true
}
func newServer(root, data string) (*Server, error) {
	profile, ok := romProfile(os.Getenv("NXT_FILE_ROM"))
	if !ok {
		return nil, errors.New("ROM không được hỗ trợ")
	}
	root, fd, e := makeServerRoot(root)
	if e != nil {
		return nil, e
	}
	if e = os.MkdirAll(data, 0700); e != nil {
		fd.Close()
		return nil, e
	}
	data, _ = filepath.Abs(data)
	if resolved, err := filepath.EvalSymlinks(data); err == nil {
		data = resolved
	}
	s := &Server{rom: profile, root: root, rootFD: fd, data: data, uploads: map[string]*Upload{}, sessions: map[string]Session{}, attempts: map[string][]time.Time{}, jobs: make(chan *Task, 16), stop: make(chan struct{}), token: randomID()}
	s.usbProbe = func() WiredStatus { return probeWired("/sys", "/proc") }
	pinBytes := make([]byte, 4)
	rand.Read(pinBytes)
	pin := uint32(pinBytes[0])<<24 | uint32(pinBytes[1])<<16 | uint32(pinBytes[2])<<8 | uint32(pinBytes[3])
	s.pin = fmt.Sprintf("%06d", 100000+pin%900000)
	if rel, e := filepath.Rel(root, filepath.Dir(data)); e == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		s.appPath = "/" + filepath.ToSlash(rel)
	}
	if e = s.initPrivate(); e != nil {
		fd.Close()
		return nil, e
	}
	s.initOTA()
	s.previews = map[string]*os.File{}
	s.loadState()
	if e = s.loadInstaller(); e != nil {
		fd.Close()
		return nil, e
	}
	s.jobsDone = make(chan struct{})
	go s.runJobs()
	s.scanRequest = make(chan struct{}, 1)
	go s.scanLoop()
	return s, nil
}
func (s *Server) forbiddenRead(p string) bool {
	p, _ = cleanPath(p)
	p = strings.ToLower(p)
	for _, q := range s.ownFolders() {
		q = strings.ToLower(q)
		if q != "" && (p == q || strings.HasPrefix(p, q+"/")) {
			return true
		}
	}
	return false
}
func (s *Server) nativeAuth(r *http.Request) bool {
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("X-NXT-Token")), []byte(s.token)) == 1
}
func (s *Server) middleware(native bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		if native {
			if !s.nativeAuth(r) {
				http.Error(w, "Unauthorized", 401)
				return
			}
		} else {
			s.mu.Lock()
			enabled := s.enabled
			usbOnly := s.usbOnly
			s.mu.Unlock()
			if !enabled || (usbOnly && !loopbackPeer(r.RemoteAddr)) {
				http.Error(w, "Chia sẻ đang tắt trên máy.", 403)
				return
			}
			if r.Method != "GET" && r.Method != "HEAD" {
				if r.Header.Get("X-NXT-Request") != "1" {
					http.Error(w, "Request header required", 403)
					return
				}
				origin := r.Header.Get("Origin")
				if origin != "" && origin != "http://"+r.Host {
					http.Error(w, "Origin denied", 403)
					return
				}
			}
			if r.URL.Path == "/" && r.Method == "GET" {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
				w.Write(webPage)
				return
			}
			if r.URL.Path == "/auth" && r.Method == "POST" {
				s.login(w, r)
				return
			}
			cookie, e := r.Cookie("nxt_session")
			s.mu.Lock()
			session, exists := s.sessions[func() string {
				if cookie != nil {
					return cookie.Value
				}
				return ""
			}()]
			s.mu.Unlock()
			if e != nil || !exists || time.Now().After(session.Expires) {
				http.Error(w, "Đăng nhập bằng mã trên máy.", 401)
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, "/native/") && !native {
			http.NotFound(w, r)
			return
		}
		s.route(w, r, native)
	})
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var v struct {
		PIN string `json:"pin"`
	}
	if !decode(w, r, &v) {
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.attempts[ip][:0]
	for _, t := range s.attempts[ip] {
		if now.Sub(t) < time.Minute {
			a = append(a, t)
		}
	}
	if len(a) >= 8 {
		http.Error(w, "Đợi một phút rồi thử lại.", 429)
		return
	}
	s.attempts[ip] = append(a, now)
	if len(s.attempts) > 1024 {
		s.attempts = map[string][]time.Time{ip: a}
	}
	if subtle.ConstantTimeCompare([]byte(v.PIN), []byte(s.pin)) != 1 {
		http.Error(w, "Mã truy cập không đúng.", 401)
		return
	}
	id := randomID()
	if len(s.sessions) > 32 {
		s.sessions = map[string]Session{}
	}
	s.sessions[id] = Session{now.Add(6 * time.Hour)}
	http.SetCookie(w, &http.Cookie{Name: "nxt_session", Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 21600})
	reply(w, map[string]any{"ok": true, "version": version})
}
func (s *Server) route(w http.ResponseWriter, r *http.Request, native bool) {
	p := r.URL.Path
	if native && s.otaRoutes(w, r) {
		return
	}
	if r.Method != "GET" {
		s.otaGate.RLock()
		defer s.otaGate.RUnlock()
		s.otaMu.Lock()
		frozen := s.otaApplying
		s.otaMu.Unlock()
		if frozen {
			fail(w, errors.New("Ứng dụng đang chuẩn bị cập nhật; không nhận thêm thao tác ghi tệp"))
			return
		}
	}
	if s.folderRoutes(w, r) {
		return
	}
	if native && (s.installRoutes(w, r) || s.archiveRoutes(w, r) || s.deleteRoutes(w, r) || s.previewRoutes(w, r)) {
		return
	}
	if r.Method == "POST" && (p == "/api/mkdir" || p == "/api/rename" || p == "/api/trash" || p == "/api/restore") {
		defer s.touch()
	}
	switch {
	case p == "/native/state" && r.Method == "GET":
		s.state(w)
		return
	case p == "/native/wired" && r.Method == "GET":
		s.wiredState(w)
		return
	case p == "/native/share" && r.Method == "POST":
		var v struct {
			Enabled bool   `json:"enabled"`
			Rotate  bool   `json:"rotate"`
			Mode    string `json:"mode"`
		}
		if !decode(w, r, &v) {
			return
		}
		if v.Mode != "" && v.Mode != "wifi" && v.Mode != "usb" {
			fail(w, errors.New("Chế độ truyền không hợp lệ"))
			return
		}
		if v.Enabled && v.Mode == "usb" && !s.wiredStatus().Available {
			fail(w, errors.New("ROM chưa có ADB hoạt động. Xem hướng dẫn USB trên màn hình."))
			return
		}
		s.mu.Lock()
		nextUSB := v.Mode == "usb"
		if v.Mode == "" && (v.Rotate || !v.Enabled) {
			nextUSB = s.usbOnly
		}
		if nextUSB != s.usbOnly {
			for _, u := range s.uploads {
				if u.Busy || (u.State == "accepted" && u.Offset < u.Size) {
					s.mu.Unlock()
					fail(w, errors.New("Hoàn tất hoặc tạm dừng lượt truyền trước khi đổi Wi-Fi/USB."))
					return
				}
			}
		}
		s.usbOnly = nextUSB
		s.enabled = v.Enabled
		if v.Rotate {
			b := make([]byte, 4)
			rand.Read(b)
			s.pin = fmt.Sprintf("%06d", 100000+(uint32(b[0])<<16|uint32(b[1])<<8|uint32(b[2]))%900000)
			s.sessions = map[string]Session{}
		}
		s.mu.Unlock()
		reply(w, map[string]bool{"ok": true})
		return
	case p == "/native/receive" && r.Method == "POST":
		s.accept(w, r)
		return
	case p == "/api/state" && r.Method == "GET":
		s.publicState(w)
		return
	case p == "/api/list" && r.Method == "GET":
		dir, err := cleanPath(r.URL.Query().Get("path"))
		if err != nil {
			fail(w, err)
			return
		}
		if s.forbiddenRead(dir) {
			fail(w, errors.New("Vị trí riêng được bảo vệ"))
			return
		}
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		q := r.URL.Query()
		v, e := s.listEntries(dir, ListOptions{Order: q.Get("sort"), Offset: offset, Limit: limit, Folders: q.Get("folders") == "1", Hidden: q.Get("hidden") == "1"})
		if e != nil {
			fail(w, e)
			return
		}
		reply(w, v)
		return
	case p == "/api/download" && (r.Method == "GET" || r.Method == "HEAD"):
		name, e := cleanPath(r.URL.Query().Get("path"))
		if e != nil || s.forbiddenRead(name) {
			fail(w, errors.New("Tệp được bảo vệ"))
			return
		}
		f, e := s.openFile(name, syscall.O_RDONLY, 0)
		if e != nil {
			fail(w, e)
			return
		}
		defer f.Close()
		st, _ := f.Stat()
		w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+urlPathEscape(path.Base(name)))
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, path.Base(name), st.ModTime(), f)
		return
	case p == "/api/mkdir" && r.Method == "POST":
		var v struct {
			Path string `json:"path"`
			Name string `json:"name"`
		}
		if !decode(w, r, &v) {
			return
		}
		s.fsMu.Lock()
		e := s.mkdir(v.Path, v.Name)
		s.fsMu.Unlock()
		if e != nil {
			fail(w, e)
			return
		}
		reply(w, map[string]bool{"ok": true})
		return
	case p == "/api/rename" && r.Method == "POST":
		var v struct {
			Path string `json:"path"`
			Name string `json:"name"`
		}
		if !decode(w, r, &v) {
			return
		}
		s.fsMu.Lock()
		e := s.rename(v.Path, v.Name)
		s.fsMu.Unlock()
		if e != nil {
			fail(w, e)
			return
		}
		reply(w, map[string]bool{"ok": true})
		return
	case p == "/api/trash" && r.Method == "GET":
		s.mu.Lock()
		out := append([]Trash{}, s.trash...)
		s.mu.Unlock()
		reply(w, out)
		return
	case p == "/api/trash" && r.Method == "POST":
		var v struct {
			Paths []string `json:"paths"`
		}
		if !decode(w, r, &v) {
			return
		}
		if len(v.Paths) > 128 {
			fail(w, errors.New("Chọn tối đa 128 mục một lần"))
			return
		}
		for _, p := range v.Paths {
			if e := s.trashOne(p); e != nil {
				fail(w, e)
				return
			}
		}
		reply(w, map[string]bool{"ok": true})
		return
	case p == "/api/restore" && r.Method == "POST":
		var v struct {
			ID string `json:"id"`
		}
		if !decode(w, r, &v) {
			return
		}
		if e := s.restore(v.ID); e != nil {
			fail(w, e)
			return
		}
		reply(w, map[string]bool{"ok": true})
		return
	case p == "/api/copy" && r.Method == "POST":
		s.queueCopy(w, r)
		return
	case p == "/api/extract" && r.Method == "POST":
		s.queueExtract(w, r)
		return
	case p == "/native/conflict" && r.Method == "POST":
		s.resolveConflict(w, r)
		return
	case p == "/api/task" && r.Method == "POST":
		var v struct {
			ID     string `json:"id"`
			Action string `json:"action"`
		}
		if !decode(w, r, &v) {
			return
		}
		s.mu.Lock()
		found := false
		for _, t := range s.tasks {
			if t.ID == v.ID && t.State != "done" && t.State != "error" && t.State != "canceled" {
				found = true
				switch v.Action {
				case "pause":
					t.State = "paused"
				case "resume":
					t.State = "running"
				case "cancel":
					t.State = "canceled"
				default:
					found = false
				}
			}
		}
		s.mu.Unlock()
		if !found {
			fail(w, errors.New("Tác vụ không khả dụng"))
			return
		}
		reply(w, map[string]bool{"ok": true})
		return
	case p == "/api/uploads" && r.Method == "POST":
		s.beginUpload(w, r)
		return
	case strings.HasPrefix(p, "/api/uploads/"):
		s.uploadRoute(w, r, strings.TrimPrefix(p, "/api/uploads/"))
		return
	default:
		http.NotFound(w, r)
	}
}
func urlPathEscape(v string) string {
	var b strings.Builder
	for _, c := range []byte(v) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-_.~", rune(c)) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
func (s *Server) state(w http.ResponseWriter) {
	ota := s.otaSnapshot()
	disk := s.disk()
	ips := localIPs()
	s.mu.Lock()
	incoming := []Upload{}
	for _, u := range s.uploads {
		if u.ParentID == "" && (u.State == "pending" || u.State == "accepted" || u.State == "paused" || u.State == "error") {
			out := *u
			out.Fingerprint = "" // Resume identity can contain the entire folder manifest.
			incoming = append(incoming, out)
		}
	}
	sort.Slice(incoming, func(i, j int) bool { return incoming[i].ID < incoming[j].ID })
	out := map[string]any{"revision": s.revision, "version": version, "disk": disk, "share": s.enabled, "usb_only": s.usbOnly, "pin": s.pin, "port": s.lanPort, "ips": ips, "incoming": incoming, "tasks": s.visibleTasksLocked(), "scan": s.scan, "ota": ota, "conflict": s.firstConflictLocked()}
	s.mu.Unlock()
	reply(w, out)
}

// deviceShowsHidden reports the handheld's "Tệp ẩn" setting, so the Wi-Fi/USB
// page opens with the same view. The page may still change it for itself.
func (s *Server) deviceShowsHidden() bool {
	b, e := os.ReadFile(filepath.Join(s.data, "preferences.json"))
	if e != nil || len(b) > 64<<10 {
		return false
	}
	var p struct {
		Hidden bool `json:"hidden"`
	}
	return json.Unmarshal(b, &p) == nil && p.Hidden
}
func (s *Server) publicState(w http.ResponseWriter) {
	disk := s.disk()
	s.mu.Lock()
	out := map[string]any{"version": version, "disk": disk, "tasks": s.visibleTasksLocked(), "share": s.enabled, "usb_only": s.usbOnly, "max_chunk": 32 * 1024 * 1024, "show_hidden": s.deviceShowsHidden()}
	s.mu.Unlock()
	reply(w, out)
}

func (s *Server) visibleTasksLocked() []Task {
	visible := []Task{}
	for _, t := range s.tasks {
		if t.State != "canceled" {
			visible = append(visible, *t)
		}
	}
	return visible
}
func localIPs() []string {
	ips := []string{}
	as, _ := net.InterfaceAddrs()
	for _, a := range as {
		ip, _, e := net.ParseCIDR(a.String())
		if e == nil && !ip.IsLoopback() && ip.To4() != nil {
			ips = append(ips, ip.String())
		}
	}
	return ips
}

// writeReady publishes the ready file with its content in one step: whoever
// waits for the file to appear must never read it while it is still empty.
func writeReady(name, content string) error {
	temp := name + ".tmp"
	if e := os.WriteFile(temp, []byte(content), 0600); e != nil {
		return e
	}
	return os.Rename(temp, name)
}
func main() {
	root := flag.String("root", "/mnt/SDCARD", "SD card root")
	data := flag.String("data", "data", "persistent app data")
	ready := flag.String("ready", "data/worker.ready", "private ready file")
	parent := flag.Int("parent", 0, "launcher PID; exit if it disappears")
	port := flag.Int("port", 8080, "LAN port")
	ver := flag.Bool("version", false, "version")
	deviceInfo := flag.Bool("device-info", false, "compiled device profile")
	otaApply := flag.String("ota-apply", "", "apply a prepared OTA after UI/worker exit")
	otaRecover := flag.String("ota-recover", "", "recover an interrupted OTA before startup")
	flag.Parse()
	if *deviceInfo {
		fmt.Println(deviceKey())
		return
	}
	if *otaApply != "" || *otaRecover != "" {
		target := *otaApply
		if target == "" {
			target = *otaRecover
		}
		app, err := trustedOTAApp(target)
		if err == nil {
			if *otaApply != "" {
				err = applyOTA(app)
			} else {
				err = recoverOTA(app)
			}
		}
		if err != nil {
			log.Print(err)
			os.Exit(1)
		}
		return
	}
	if *ver {
		fmt.Println("NXT Retro File worker " + version)
		return
	}
	s, e := newServer(*root, *data)
	if e != nil {
		log.Fatal(e)
	}
	defer s.rootFD.Close()
	local, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		log.Fatal(e)
	}
	lan, e := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", *port))
	if e != nil {
		lan, e = net.Listen("tcp4", "0.0.0.0:0")
	}
	if e != nil {
		local.Close()
		log.Fatal(e)
	}
	s.localPort = local.Addr().(*net.TCPAddr).Port
	s.lanPort = lan.Addr().(*net.TCPAddr).Port
	ls := &http.Server{Handler: s.middleware(true), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	hs := &http.Server{Handler: s.middleware(false), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	go ls.Serve(local)
	go hs.Serve(lan)
	content := fmt.Sprintf("%d\n%s\n%d\n", s.localPort, s.token, s.lanPort)
	if e = writeReady(*ready, content); e != nil {
		log.Fatal(e)
	}
	log.Printf("NXT Retro File %s ready (LAN initially disabled)", version)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	if *parent > 0 {
		go func() {
			name := fmt.Sprintf("/proc/%d/stat", *parent)
			original, _ := os.ReadFile(name)
			fields := strings.Fields(string(original))
			stamp := ""
			if len(fields) > 21 {
				stamp = fields[21]
			}
			for {
				time.Sleep(time.Second)
				b, e := os.ReadFile(name)
				f := strings.Fields(string(b))
				if e != nil || len(f) < 22 || f[21] != stamp {
					select {
					case signals <- syscall.SIGTERM:
					default:
					}
					return
				}
			}
		}()
	}
	<-signals
	close(s.stop)
	s.otaMu.Lock()
	if s.otaCancel != nil {
		s.otaCancel()
	}
	s.otaMu.Unlock()
	s.mu.Lock()
	s.enabled = false
	for _, t := range s.tasks {
		if t.State == "running" || t.State == "paused" || t.State == "queued" {
			t.State = "canceled"
		}
	}
	s.persistUploadsLocked()
	s.mu.Unlock()
	hs.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ls.Shutdown(ctx)
	select {
	case <-s.jobsDone:
	case <-time.After(4 * time.Second):
	}
	os.Remove(*ready)
}
