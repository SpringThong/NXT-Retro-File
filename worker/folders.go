// SPDX-License-Identifier: MIT
package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"strings"
	"syscall"
	"time"
)

type FolderEntry struct {
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	Directory bool   `json:"directory,omitempty"`
}

func ticketEqual(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func (s *Server) folderRoutes(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path == "/api/folders" && r.Method == "POST" {
		var v struct {
			Name        string        `json:"name"`
			Dest        string        `json:"dest"`
			Entries     []FolderEntry `json:"entries"`
			Fingerprint string        `json:"fingerprint"`
			ResumeID    string        `json:"resume_id"`
			Ticket      string        `json:"ticket"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 2*1024*1024)
		d := json.NewDecoder(r.Body)
		d.DisallowUnknownFields()
		if e := d.Decode(&v); e != nil {
			fail(w, errors.New("Danh sách thư mục không hợp lệ hoặc quá 2 MB"))
			return true
		}
		if e := validName(v.Name); e != nil {
			fail(w, e)
			return true
		}
		if len(v.Entries) > 10000 {
			fail(w, errors.New("Mỗi lượt gửi tối đa 10.000 mục"))
			return true
		}
		var size int64
		seen := map[string]bool{}
		dirs := map[string]bool{}
		for _, e := range v.Entries {
			if !safeZipName(e.Path) || strings.HasSuffix(e.Path, "/") {
				fail(w, errors.New("Đường dẫn con không hợp lệ"))
				return true
			}
			for _, part := range strings.Split(e.Path, "/") {
				if validName(part) != nil {
					fail(w, errors.New("Tên trong thư mục không hợp lệ"))
					return true
				}
			}
			key := strings.ToLower(e.Path)
			if seen[key] || e.Size < 0 || e.Size > 1<<40 || size > 1<<40-e.Size {
				fail(w, errors.New("Trùng đường dẫn hoặc sai dung lượng"))
				return true
			}
			seen[key] = true
			dirs[key] = e.Directory
			size += e.Size
		}
		// Reject file/ancestor conflicts, including case aliases on FAT.
		for _, e := range v.Entries {
			for p := path.Dir(e.Path); p != "."; p = path.Dir(p) {
				if seen[strings.ToLower(p)] {
					if !dirs[strings.ToLower(p)] {
						fail(w, errors.New("Một tệp bị dùng làm thư mục cha"))
						return true
					}
				}
			}
		}
		dest := v.Dest
		if dest == "auto" || dest == "" {
			dest = "/Downloads"
		}
		dest, e := cleanPath(dest)
		if e != nil || s.writableFolder(path.Join(dest, v.Name)) != nil {
			fail(w, errors.New("Đích không hợp lệ"))
			return true
		}
		dir, e := s.openDir(dest)
		if e != nil {
			dest = "/"
		} else {
			dir.Close()
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if u := s.uploads[v.ResumeID]; u != nil && u.Directory && ticketEqual(v.Ticket, u.Ticket) && u.Fingerprint == v.Fingerprint && u.Size == size {
			reply(w, map[string]any{"upload": u, "ticket": u.Ticket})
			return true
		}
		count := 0
		for _, u := range s.uploads {
			if u.ParentID == "" && (u.State == "pending" || u.State == "accepted" || u.State == "paused") {
				count++
			}
		}
		if count >= 16 {
			fail(w, errors.New("Vùng chờ đã đầy"))
			return true
		}
		u := &Upload{ID: randomID(), Ticket: randomID(), Name: v.Name, Dest: dest, Size: size, State: "pending", Fingerprint: v.Fingerprint, Directory: true, Entries: v.Entries, Updated: time.Now().Unix()}
		s.uploads[u.ID] = u
		s.persistUploadsLocked(u)
		reply(w, map[string]any{"upload": u, "ticket": u.Ticket})
		return true
	}
	if r.URL.Path == "/api/folder-entry" && r.Method == "POST" {
		var v struct {
			ID     string `json:"id"`
			Ticket string `json:"ticket"`
			Path   string `json:"path"`
		}
		if !decode(w, r, &v) {
			return true
		}
		s.fsMu.Lock()
		defer s.fsMu.Unlock()
		s.mu.Lock()
		g := s.uploads[v.ID]
		if g == nil || !g.Directory || !ticketEqual(v.Ticket, g.Ticket) || g.State != "accepted" {
			s.mu.Unlock()
			fail(w, errors.New("Thư mục chưa được chấp nhận"))
			return true
		}
		if g.entryLookup == nil {
			g.entryLookup = make(map[string]FolderEntry, len(g.Entries))
			g.childLookup = map[string]string{}
			for _, entry := range g.Entries {
				g.entryLookup[entry.Path] = entry
			}
			for _, child := range s.uploads {
				if child.ParentID == g.ID {
					g.childLookup[child.Relative] = child.ID
				}
			}
		}
		if child := s.uploads[g.childLookup[v.Path]]; child != nil {
			out := *child
			s.mu.Unlock()
			reply(w, map[string]any{"upload": out, "ticket": out.Ticket})
			return true
		}
		entry, approved := g.entryLookup[v.Path]
		root := g.Root
		s.mu.Unlock()
		if !approved || entry.Directory {
			fail(w, errors.New("Tệp không nằm trong danh sách đã duyệt"))
			return true
		}
		dest := path.Join(root, path.Dir(entry.Path))
		if e := s.ensureDirs(dest); e != nil {
			fail(w, e)
			return true
		}
		if e := s.writable(path.Join(dest, path.Base(entry.Path))); e != nil {
			fail(w, e)
			return true
		}
		u := &Upload{ID: randomID(), Ticket: randomID(), Name: path.Base(entry.Path), Dest: dest, Size: entry.Size, State: "accepted", ParentID: g.ID, Relative: entry.Path, Updated: time.Now().Unix()}
		f, e := s.openFile("/.nxtfile/staging/"+u.ID+".part", syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL, 0600)
		if e != nil {
			fail(w, e)
			return true
		}
		f.Close()
		s.mu.Lock()
		s.uploads[u.ID] = u
		g.childLookup[entry.Path] = u.ID
		s.persistUploadsLocked(u)
		s.mu.Unlock()
		reply(w, map[string]any{"upload": u, "ticket": u.Ticket})
		return true
	}
	if strings.HasPrefix(r.URL.Path, "/api/folders/") {
		id := strings.TrimPrefix(r.URL.Path, "/api/folders/")
		if r.Method == "POST" && r.URL.Query().Get("action") != "" {
			s.controlUpload(w, id, r.Header.Get("X-NXT-Upload"), r.URL.Query().Get("action"), false)
			return true
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		g := s.uploads[id]
		if g == nil || !g.Directory || !ticketEqual(r.Header.Get("X-NXT-Upload"), g.Ticket) {
			http.Error(w, "Folder ticket required", 403)
			return true
		}
		if r.Method == "GET" {
			reply(w, g)
			return true
		}
		if r.Method == "POST" && r.URL.Query().Get("finish") == "1" {
			if g.State != "accepted" && g.State != "done" {
				fail(w, errors.New("Thư mục chưa được nhận"))
				return true
			}
			done := map[string]bool{}
			for _, child := range s.uploads {
				if child.ParentID == g.ID && (child.State == "done" || child.State == "skipped") {
					done[child.Relative] = true
				}
			}
			for _, e := range g.Entries {
				if e.Directory {
					continue
				}
				if !done[e.Path] {
					fail(w, errors.New("Chưa gửi đủ tệp trong thư mục"))
					return true
				}
			}
			g.State = "done"
			s.persistUploadsLocked(g)
			reply(w, g)
			return true
		}
		http.Error(w, "Method not allowed", 405)
		return true
	}
	return false
}
func (s *Server) acceptFolder(w http.ResponseWriter, u *Upload, accept bool, dest string) {
	s.mu.Lock()
	state, id, name, size, offset, root := u.State, u.ID, u.Name, u.Size, u.Offset, u.Root
	if !accept {
		if state == "pending" {
			u.State = "rejected"
		} else {
			u.State = "paused"
			for _, c := range s.uploads {
				if c.ParentID == id && c.State == "accepted" {
					c.State = "paused"
					s.persistUploadsLocked(c)
				}
			}
		}
		s.persistUploadsLocked(u)
		s.mu.Unlock()
		reply(w, map[string]bool{"ok": true})
		return
	}
	s.mu.Unlock()
	if state == "accepted" {
		reply(w, map[string]bool{"ok": true})
		return
	}
	d := s.disk()
	if d.ReadOnly || uint64(size-offset) > d.Available {
		fail(w, errors.New("Không đủ chỗ để nhận thư mục"))
		return
	}
	if root == "" {
		if dest == "" {
			dest = u.Dest
		}
		p, e := cleanPath(dest)
		if e != nil {
			fail(w, e)
			return
		}
		if e = s.writableFolder(path.Join(p, name)); e != nil {
			fail(w, e)
			return
		}
		root = path.Join(p, name)
		info, e := s.entryInfo(root)
		if e != nil && !errors.Is(e, syscall.ENOENT) {
			fail(w, e)
			return
		}
		if e == nil && !info.IsDir() {
			fail(w, errors.New("Đích có tệp trùng tên thư mục; hãy đổi tên hoặc chọn nơi nhận khác"))
			return
		}
		// Validate the full approved manifest before creating any files.
		for _, entry := range u.Entries {
			target := path.Join(root, entry.Path)
			if entry.Directory {
				e = s.writableFolder(target)
			} else {
				e = s.writable(target)
			}
			if e != nil {
				fail(w, e)
				return
			}
		}
		if info == nil {
			if e = s.mkdirInternal(root); e != nil {
				fail(w, e)
				return
			}
		}
		for _, a := range u.Entries {
			if a.Directory {
				if e = s.ensureDirs(path.Join(root, a.Path)); e != nil {
					fail(w, e)
					return
				}
			}
		}
		dest = p
	}
	s.mu.Lock()
	u.State = "accepted"
	u.Root = root
	if dest != "" {
		u.Dest = dest
	}
	for _, c := range s.uploads {
		if c.ParentID == id && c.State == "paused" {
			c.State = "accepted"
			s.persistUploadsLocked(c)
		}
	}
	s.persistUploadsLocked(u)
	s.mu.Unlock()
	s.touch()
	reply(w, map[string]bool{"ok": true})
}
