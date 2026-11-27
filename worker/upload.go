// SPDX-License-Identifier: MIT
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Coalesce the small reads delivered by TCP before writing to the SD card.
// One bounded buffer is reused; large HTTP windows never become large RAM buffers.
var uploadBuffers = sync.Pool{New: func() any { return new([256 * 1024]byte) }}

type savedUpload struct {
	Upload
	Secret  string        `json:"secret"`
	Entries []FolderEntry `json:"entries,omitempty"`
}

// Folder manifests are immutable. Persist them once, and store only the
// changed child record; copying a large manifest for every 8 MiB chunk would
// otherwise dominate small-file transfers.
func (s *Server) persistUploadsLocked(dirty ...*Upload) {
	// A child record cannot change its parent's approval or destination. Its
	// bytes are reconstructed from staging on restart, so avoid rewriting and
	// syncing every unrelated top-level transfer for each child update.
	writeRoot := len(dirty) == 0
	for _, u := range dirty {
		writeRoot = writeRoot || u.ParentID == ""
	}
	if writeRoot {
		out := []savedUpload{}
		for _, u := range s.uploads {
			if u.ParentID == "" {
				out = append(out, savedUpload{*u, u.Ticket, nil})
			}
		}
		atomicJSON(filepath.Join(s.data, "uploads.json"), out)
	}
	for _, u := range dirty {
		if u.ParentID != "" {
			dir := filepath.Join(s.data, "upload-children")
			os.MkdirAll(dir, 0700)
			atomicJSON(filepath.Join(dir, u.ID+".json"), savedUpload{*u, u.Ticket, nil})
		} else if u.Directory {
			dir := filepath.Join(s.data, "folder-manifests")
			os.MkdirAll(dir, 0700)
			name := filepath.Join(dir, u.ID+".json")
			if _, e := os.Stat(name); os.IsNotExist(e) {
				atomicJSON(name, u.Entries)
			}
		}
	}
}
func (s *Server) loadState() {
	b, e := os.ReadFile(filepath.Join(s.data, "uploads.json"))
	saved := []savedUpload{}
	if e == nil {
		json.Unmarshal(b, &saved)
	}
	children, _ := os.ReadDir(filepath.Join(s.data, "upload-children"))
	for _, file := range children {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") || !validID(strings.TrimSuffix(file.Name(), ".json")) {
			continue
		}
		v, e := os.ReadFile(filepath.Join(s.data, "upload-children", file.Name()))
		if e == nil {
			var child savedUpload
			if json.Unmarshal(v, &child) == nil {
				saved = append(saved, child)
			}
		}
	}
	for _, v := range saved {
		u := v.Upload
		u.Ticket = v.Secret
		if !validID(u.ID) || !validID(u.Ticket) {
			continue
		}
		u.Entries = v.Entries
		if u.Directory && u.Entries == nil {
			b, e := os.ReadFile(filepath.Join(s.data, "folder-manifests", u.ID+".json"))
			if e == nil {
				json.Unmarshal(b, &u.Entries)
			} else {
				u.State = "error"
				u.Error = "Danh sách thư mục tải dở không còn"
			}
		}
		if !u.Directory && (u.State == "accepted" || u.State == "paused") {
			f, e := s.openFile("/.nxtfile/staging/"+u.ID+".part", syscall.O_RDONLY, 0)
			if e != nil {
				u.State = "error"
				u.Error = "Tệp tải dở không còn"
			} else {
				st, _ := f.Stat()
				f.Close()
				u.Offset = st.Size()
				if u.Offset > u.Size {
					u.State = "error"
					u.Error = "Tệp tải dở sai dung lượng"
				}
			}
		}
		s.uploads[u.ID] = &u
	}
	for _, g := range s.uploads {
		if g.Directory {
			g.Offset = 0
			for _, u := range s.uploads {
				if u.ParentID == g.ID {
					g.Offset += u.Offset
				}
			}
		}
	}
	b, e = os.ReadFile(filepath.Join(s.data, "trash.json"))
	if e == nil {
		json.Unmarshal(b, &s.trash)
	}
	if s.trash == nil {
		s.trash = []Trash{}
	}
}
func (s *Server) beginUpload(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Name        string `json:"name"`
		Dest        string `json:"dest"`
		Size        int64  `json:"size"`
		Fingerprint string `json:"fingerprint"`
		ResumeID    string `json:"resume_id"`
		Ticket      string `json:"ticket"`
	}
	if !decode(w, r, &v) {
		return
	}
	if v.ResumeID != "" {
		s.mu.Lock()
		u := s.uploads[v.ResumeID]
		if u != nil && v.Ticket == u.Ticket && v.Fingerprint == u.Fingerprint && v.Size == u.Size {
			out := *u
			s.mu.Unlock()
			reply(w, map[string]any{"upload": out, "ticket": v.Ticket})
			return
		}
		s.mu.Unlock()
	}
	if e := validName(v.Name); e != nil {
		fail(w, e)
		return
	}
	if v.Size < 0 || v.Size > 1<<40 {
		fail(w, errors.New("Dung lượng không hợp lệ"))
		return
	}
	dest, e := cleanPath(v.Dest)
	if e != nil {
		fail(w, e)
		return
	}
	if v.Dest == "" || v.Dest == "auto" {
		switch kind(v.Name, false) {
		case "audio":
			dest = "/Music"
		case "video":
			dest = "/Movies"
		case "book":
			dest = "/Books"
		default:
			dest = "/Downloads"
		}
	}
	if s.protected(path.Join(dest, v.Name)) {
		fail(w, errors.New("Đích được bảo vệ"))
		return
	}
	d, e := s.openDir(dest)
	if e != nil {
		dest = "/"
	} else {
		d.Close()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	pending := 0
	for _, u := range s.uploads {
		if u.ParentID == "" && (u.State == "pending" || u.State == "accepted") {
			pending++
		}
	}
	if pending >= 16 {
		fail(w, errors.New("Vùng chờ đã đầy; xử lý các tệp trên máy trước"))
		return
	}
	u := &Upload{ID: randomID(), Ticket: randomID(), Name: v.Name, Dest: dest, Size: v.Size, State: "pending", Fingerprint: v.Fingerprint, Updated: time.Now().Unix()}
	s.uploads[u.ID] = u
	s.persistUploadsLocked(u)
	reply(w, map[string]any{"upload": u, "ticket": u.Ticket})
}
func (s *Server) accept(w http.ResponseWriter, r *http.Request) {
	var v struct {
		ID     string `json:"id"`
		Accept bool   `json:"accept"`
		Dest   string `json:"dest"`
		Action string `json:"action"`
	}
	if !decode(w, r, &v) {
		return
	}
	if v.Action != "" {
		s.controlUpload(w, v.ID, "", v.Action, true)
		return
	}
	s.fsMu.Lock()
	defer s.fsMu.Unlock()
	s.mu.Lock()
	u := s.uploads[v.ID]
	if u == nil || u.State == "done" || u.State == "rejected" || u.State == "canceled" {
		s.mu.Unlock()
		fail(w, errors.New("Tệp không còn chờ nhận"))
		return
	}
	if u.Directory {
		s.mu.Unlock()
		s.acceptFolder(w, u, v.Accept, v.Dest)
		return
	}
	if !v.Accept {
		if u.State == "accepted" || u.State == "paused" {
			u.State = "paused"
		} else {
			u.State = "rejected"
		}
		s.persistUploadsLocked(u)
		s.mu.Unlock()
		reply(w, map[string]bool{"ok": true})
		return
	}
	if u.State == "accepted" {
		s.mu.Unlock()
		reply(w, map[string]bool{"ok": true})
		return
	}
	if u.Busy {
		s.mu.Unlock()
		fail(w, errors.New("Đợi khối dữ liệu đang ghi kết thúc rồi thử lại"))
		return
	}
	resuming := u.State == "paused"
	size, offset := u.Size, u.Offset
	dest := u.Dest
	name, id := u.Name, u.ID
	s.mu.Unlock()
	disk := s.disk()
	if disk.ReadOnly || uint64(size-offset) > disk.Available {
		fail(w, errors.New("Không đủ chỗ trống hoặc thẻ chỉ đọc"))
		return
	}
	if v.Dest != "" && !resuming {
		dest = v.Dest
	}
	var e error
	dest, e = cleanPath(dest)
	if e != nil {
		fail(w, e)
		return
	}
	if e = s.writable(path.Join(dest, name)); e != nil {
		fail(w, e)
		return
	}
	d, e := s.openDir(dest)
	if e != nil {
		fail(w, e)
		return
	}
	d.Close()
	flags := syscall.O_WRONLY
	if !resuming {
		flags |= syscall.O_CREAT | syscall.O_EXCL
	}
	f, e := s.openFile("/.nxtfile/staging/"+id+".part", flags, 0600)
	if e != nil {
		fail(w, e)
		return
	}
	st, e := f.Stat()
	f.Close()
	if e != nil || st.Size() > size {
		fail(w, errors.New("Tệp tải dở sai dung lượng"))
		return
	}
	s.mu.Lock()
	u.State = "accepted"
	u.Dest = dest
	u.Offset = st.Size()
	u.Error = ""
	s.persistUploadsLocked(u)
	s.mu.Unlock()
	reply(w, map[string]bool{"ok": true})
}

func (s *Server) uploadRoute(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method == "POST" && r.URL.Query().Get("action") != "" {
		s.controlUpload(w, id, r.Header.Get("X-NXT-Upload"), r.URL.Query().Get("action"), false)
		return
	}
	s.mu.Lock()
	u := s.uploads[id]
	if u == nil || r.Header.Get("X-NXT-Upload") != u.Ticket {
		s.mu.Unlock()
		http.Error(w, "Upload ticket required", 403)
		return
	}
	if r.Method == "GET" {
		out := *u
		s.mu.Unlock()
		reply(w, out)
		return
	}
	if r.Method == "POST" && r.URL.Query().Get("finish") == "1" {
		if u.State != "accepted" || u.Busy || u.Offset != u.Size {
			s.mu.Unlock()
			fail(w, errors.New("Tệp chưa nhận đủ"))
			return
		}
		u.Busy = true
		s.mu.Unlock()
		s.finishUpload(w, r, u)
		return
	}
	if r.Method != "PUT" {
		s.mu.Unlock()
		http.Error(w, "Method not allowed", 405)
		return
	}
	offset, e := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if e != nil || u.State != "accepted" || u.Busy || offset != u.Offset || r.ContentLength <= 0 || r.ContentLength > 32*1024*1024 || offset+r.ContentLength > u.Size {
		s.mu.Unlock()
		http.Error(w, "Sai vị trí hoặc kích thước khối; đọc lại trạng thái", 409)
		return
	}
	u.Busy = true
	u.Error = ""
	s.mu.Unlock()
	f, e := s.openFile("/.nxtfile/staging/"+id+".part", syscall.O_WRONLY, 0600)
	if e == nil {
		_, e = f.Seek(offset, io.SeekStart)
	}
	var n int64
	if e == nil {
		reader := io.LimitReader(r.Body, r.ContentLength)
		buffer := uploadBuffers.Get().(*[256 * 1024]byte)
		defer uploadBuffers.Put(buffer)
		buf := buffer[:]
		for {
			s.mu.Lock()
			allowed := s.enabled && u.State == "accepted"
			s.mu.Unlock()
			if !allowed {
				e = errors.New("Đã tạm dừng chia sẻ hoặc tệp")
				break
			}
			k, re := io.ReadAtLeast(reader, buf, 64*1024)
			if k > 0 {
				s.mu.Lock()
				allowed = s.enabled && u.State == "accepted"
				s.mu.Unlock()
				if !allowed {
					e = errors.New("Đã dừng nhận tệp")
					break
				}
				var written int
				written, e = f.Write(buf[:k])
				n += int64(written)
				s.mu.Lock()
				u.Offset = offset + n
				if g := s.uploads[u.ParentID]; g != nil {
					g.Offset += int64(written)
				}
				s.mu.Unlock()
				if e != nil {
					break
				}
			}
			if re == io.EOF || re == io.ErrUnexpectedEOF {
				e = nil
				break
			}
			if re != nil {
				e = re
				break
			}
		}
		if e == nil && n != r.ContentLength {
			e = io.ErrUnexpectedEOF
		}
	}
	if f != nil {
		f.Close()
	}
	s.mu.Lock()
	u.Offset = offset + n
	u.Updated = time.Now().Unix()
	u.Busy = false
	if e != nil && u.State == "accepted" {
		u.Error = "Kết nối gián đoạn; có thể tiếp tục"
	}
	// The staging inode is the authoritative resume offset (see loadState).
	// Approval, pause/cancel and finish remain durable transitions. Progress
	// alone needs no JSON rewrite or SD flush at an HTTP chunk boundary.
	out := *u
	s.mu.Unlock()
	if e != nil {
		http.Error(w, "Khối chưa hoàn tất; tiếp tục từ trạng thái mới", 409)
		return
	}
	if out.State == "done" {
		s.touch()
	}
	reply(w, out)
}
func (s *Server) finishUpload(w http.ResponseWriter, r *http.Request, u *Upload) {
	var e error
	f, e := s.openFile("/.nxtfile/staging/"+u.ID+".part", syscall.O_RDWR, 0)
	digest := ""
	if e == nil {
		st, er := f.Stat()
		if er != nil || st.Size() != u.Size {
			e = errors.New("Kích thước tệp không khớp")
		}
		if e == nil {
			e = f.Sync()
		}
		if e == nil && r.URL.Query().Get("sha256") == "1" {
			h := sha256.New()
			_, e = io.CopyBuffer(h, f, make([]byte, 1024*1024))
			digest = hex.EncodeToString(h.Sum(nil))
		}
		f.Close()
	}
	s.fsMu.Lock()
	// Serialize cancellation with the final rename and terminal state update.
	s.mu.Lock()
	if u.State != "accepted" && e == nil {
		e = errors.New("Đã dừng nhận tệp")
	}
	s.mu.Unlock()
	name := ""
	if e == nil {
		name, e = s.unique(u.Dest, u.Name)
	}
	if e == nil {
		a, er := s.openDir("/.nxtfile/staging")
		if er != nil {
			e = er
		} else {
			b, er := s.openDir(u.Dest)
			if er != nil {
				e = er
			} else {
				e = renameNoReplace(a, u.ID+".part", b, name)
				if e == nil {
					b.Sync()
				}
				b.Close()
			}
			a.Close()
		}
	}
	s.mu.Lock()
	u.Busy = false
	if e == nil {
		u.State = "done"
		u.Name = name
		u.SHA256 = digest
		u.Error = ""
		s.tasks = append([]*Task{{ID: u.ID, Name: u.Name, Detail: "Đã nhận vào " + u.Dest, State: "done", Total: u.Size, Done: u.Size, Started: time.Now().Unix()}}, s.tasks...)
	} else if u.State == "accepted" {
		u.Error = e.Error()
	}
	if len(s.tasks) > 96 {
		s.tasks = s.tasks[:96]
	}
	s.persistUploadsLocked(u)
	out := *u
	s.mu.Unlock()
	s.fsMu.Unlock()
	if e != nil {
		fail(w, e)
		return
	}
	if out.State == "done" {
		s.touch()
	}
	reply(w, out)
}

// All upload controls use fsMu before mu, matching acceptance, folder creation
// and finalization. Unlinking an in-flight staging file also prevents a late
// body read from recreating a canceled transfer.
func (s *Server) controlUpload(w http.ResponseWriter, id, ticket, action string, native bool) {
	s.fsMu.Lock()
	defer s.fsMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.uploads[id]
	if u == nil || (!native && !ticketEqual(ticket, u.Ticket)) {
		http.Error(w, "Upload ticket required", http.StatusForbidden)
		return
	}
	if action != "pause" && action != "resume" && action != "cancel" {
		fail(w, errors.New("Lệnh tác vụ không hợp lệ"))
		return
	}
	if u.State == "canceled" && action == "cancel" {
		reply(w, u)
		return
	}
	if u.State == "done" || u.State == "rejected" || u.State == "canceled" {
		fail(w, errors.New("Tác vụ đã kết thúc"))
		return
	}
	if u.ParentID != "" {
		fail(w, errors.New("Chọn tác vụ thư mục để điều khiển cả lượt gửi"))
		return
	}
	if action != "cancel" && u.State != "accepted" && u.State != "paused" {
		fail(w, errors.New("Tệp chưa được xác nhận nhận"))
		return
	}
	if action == "resume" {
		for _, c := range s.uploads {
			if (c.ID == id || c.ParentID == id) && c.Busy {
				fail(w, errors.New("Đợi khối dữ liệu đang ghi kết thúc rồi thử lại"))
				return
			}
		}
	}
	state := map[string]string{"pause": "paused", "resume": "accepted", "cancel": "canceled"}[action]
	dirty := []*Upload{}
	for _, c := range s.uploads {
		if c.ID != id && c.ParentID != id {
			continue
		}
		if c.State == "done" || c.State == "rejected" || c.State == "canceled" {
			continue
		}
		c.State, c.Error, c.Updated = state, "", time.Now().Unix()
		if action == "cancel" && !c.Directory {
			// Keep completed files; remove only the private unfinished bytes.
			d, e := s.openDir("/.nxtfile/staging")
			if e == nil {
				e = syscall.Unlinkat(int(d.Fd()), c.ID+".part")
				d.Close()
			}
			if e != nil && !errors.Is(e, syscall.ENOENT) {
				c.Error = "Không xóa được tệp tải dở: " + e.Error()
			}
		}
		dirty = append(dirty, c)
	}
	s.persistUploadsLocked(dirty...)
	reply(w, u)
}
