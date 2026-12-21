// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func (s *Server) deleteRoutes(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != "POST" || (r.URL.Path != "/native/delete" && r.URL.Path != "/native/trash/purge" && r.URL.Path != "/native/trash") {
		return false
	}
	var v struct {
		Paths   []string `json:"paths"`
		IDs     []string `json:"ids"`
		All     bool     `json:"all"`
		Confirm bool     `json:"confirm"`
	}
	if !decode(w, r, &v) {
		return true
	}
	if !v.Confirm && r.URL.Path != "/native/trash" {
		fail(w, errors.New("Cần xác nhận xóa vĩnh viễn trên máy"))
		return true
	}
	t := &Task{ID: randomID(), State: "queued", Op: "delete", Name: "Xóa vĩnh viễn"}
	if r.URL.Path == "/native/delete" || r.URL.Path == "/native/trash" {
		if len(v.Paths) < 1 || len(v.Paths) > 128 {
			fail(w, errors.New("Chọn từ 1 đến 128 mục"))
			return true
		}
		for _, p := range v.Paths {
			clean, e := cleanPath(p)
			if e != nil || s.writable(clean) != nil {
				fail(w, errors.New("Không xóa thư mục của NXT Retro File đang dùng"))
				return true
			}
			seen := false
			for _, old := range t.Paths {
				if clean == old || strings.HasPrefix(clean, old+"/") {
					seen = true
				}
			}
			if !seen {
				kept := t.Paths[:0]
				for _, old := range t.Paths {
					if !strings.HasPrefix(old, clean+"/") {
						kept = append(kept, old)
					}
				}
				t.Paths = append(kept, clean)
			}
		}
		t.Detail = fmt.Sprintf("%d mục · Không thể khôi phục", len(t.Paths))
		if r.URL.Path == "/native/trash" {
			t.Op = "trash"
			t.Name = "Đưa vào thùng rác"
			t.Detail = fmt.Sprintf("%d mục", len(t.Paths))
		}
	} else {
		t.Op = "purge"
		s.mu.Lock()
		for _, record := range s.trash {
			chosen := v.All
			for _, id := range v.IDs {
				if id == record.ID {
					chosen = true
				}
			}
			if chosen && validID(record.ID) {
				t.PurgeIDs = append(t.PurgeIDs, record.ID)
			}
		}
		s.mu.Unlock()
		if len(t.PurgeIDs) == 0 {
			fail(w, errors.New("Không có mục thùng rác hợp lệ"))
			return true
		}
		t.Detail = fmt.Sprintf("%d mục trong thùng rác · Không thể khôi phục", len(t.PurgeIDs))
	}
	if e := s.enqueue(t); e != nil {
		fail(w, e)
		return true
	}
	reply(w, map[string]string{"id": t.ID})
	return true
}
func (s *Server) deleteWalk(p string, t *Task, count *int, depth int) error {
	if e := s.checkTask(t); e != nil {
		return e
	}
	*count++
	if *count > 100000 || depth > 256 {
		return errors.New("Quá nhiều mục hoặc thư mục lồng quá sâu")
	}
	d, e := s.openDir(path.Dir(p))
	if e != nil {
		return e
	}
	st, e := os.Lstat(anchored(d, path.Base(p)))
	d.Close()
	if e != nil {
		return e
	}
	if st.IsDir() {
		dir, e := s.openDir(p)
		if e != nil {
			return e
		}
		children, e := dir.ReadDir(-1)
		dir.Close()
		if e != nil {
			return e
		}
		for _, child := range children {
			if e = s.deleteWalk(path.Join(p, child.Name()), t, count, depth+1); e != nil {
				return e
			}
		}
	}
	if e = s.removeEmptyItem(p, st.IsDir()); e != nil {
		return e
	}
	s.mu.Lock()
	if st.Mode().IsRegular() {
		t.Done += st.Size()
	}
	t.Detail = fmt.Sprintf("Đã xóa %d mục · %s", *count, path.Base(p))
	s.mu.Unlock()
	return nil
}
func (s *Server) removeEmptyItem(p string, dir bool) error {
	d, e := s.openDir(path.Dir(p))
	if e != nil {
		return e
	}
	defer d.Close()
	return os.Remove(anchored(d, path.Base(p)))
}
func (s *Server) deleteJob(t *Task) error {
	s.fsMu.Lock()
	defer s.fsMu.Unlock()
	var paths []string
	if t.Op == "purge" {
		for _, id := range t.PurgeIDs {
			if !validID(id) {
				return errors.New("Mã thùng rác không hợp lệ")
			}
			paths = append(paths, path.Join("/.nxtfile/trash", id))
		}
	} else {
		paths = t.Paths
		for _, p := range paths {
			if e := s.writable(p); e != nil {
				return e
			}
		}
	}
	var total int64
	for _, p := range paths {
		n := 0
		size, e := s.sizeTree(p, &n)
		if e == nil {
			total += size
		}
	}
	s.mu.Lock()
	t.Total = total
	s.mu.Unlock()
	count := 0
	for i, p := range paths {
		if e := s.deleteWalk(p, t, &count, 0); e != nil && !os.IsNotExist(e) {
			return e
		}
		if t.Op == "purge" {
			id := t.PurgeIDs[i]
			s.mu.Lock()
			kept := []Trash{}
			for _, r := range s.trash {
				if r.ID != id {
					kept = append(kept, r)
				}
			}
			e := atomicJSON(filepath.Join(s.data, "trash.json"), kept)
			if e == nil {
				s.trash = kept
			}
			s.mu.Unlock()
			if e != nil {
				return e
			}
		}
	}
	return nil
}

func (s *Server) trashJob(t *Task) error {
	for _, p := range t.Paths {
		if e := s.checkTask(t); e != nil {
			return e
		}
		if e := s.trashOne(p); e != nil {
			return e
		}
		s.mu.Lock()
		t.Detail = "Đã đưa vào thùng rác: " + path.Base(p)
		s.mu.Unlock()
	}
	return nil
}
