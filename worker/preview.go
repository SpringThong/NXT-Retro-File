// SPDX-License-Identifier: MIT
package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"
)

// A short-lived open file lease avoids loading media into memory or following a
// pathname after validation. The native frontend opens this exact inode via proc.
func (s *Server) previewRoutes(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Path {
	case "/native/open":
		if r.Method != "POST" {
			return false
		}
		var v struct {
			Path string `json:"path"`
		}
		if !decode(w, r, &v) {
			return true
		}
		p, e := cleanPath(v.Path)
		if e != nil || s.forbiddenRead(p) {
			fail(w, errors.New("Tệp ở vị trí được bảo vệ"))
			return true
		}
		f, e := s.openFile(p, syscall.O_RDONLY, 0)
		if e != nil {
			fail(w, e)
			return true
		}
		st, e := f.Stat()
		if e != nil {
			f.Close()
			fail(w, e)
			return true
		}
		s.mu.Lock()
		if len(s.previews) >= 8 {
			s.mu.Unlock()
			f.Close()
			fail(w, errors.New("Đóng bản xem trước hiện tại trước"))
			return true
		}
		id := randomID()
		s.previews[id] = f
		s.mu.Unlock()
		procID, e := os.Readlink("/proc/self")
		if e != nil {
			procID = fmt.Sprint(os.Getpid())
		}
		reply(w, map[string]any{"id": id, "name": path.Base(p), "size": st.Size(), "kind": kind(p, false), "fd_path": fmt.Sprintf("/proc/%s/fd/%d", procID, f.Fd())})
		return true
	case "/native/close":
		if r.Method != "POST" {
			return false
		}
		var v struct {
			ID string `json:"id"`
		}
		if !decode(w, r, &v) {
			return true
		}
		s.mu.Lock()
		f := s.previews[v.ID]
		delete(s.previews, v.ID)
		s.mu.Unlock()
		if f != nil {
			f.Close()
		}
		reply(w, map[string]bool{"ok": true})
		return true
	case "/native/zip/list":
		if r.Method != "GET" {
			return false
		}
		p, e := cleanPath(r.URL.Query().Get("path"))
		if e != nil || s.forbiddenRead(p) {
			fail(w, errors.New("ZIP không hợp lệ"))
			return true
		}
		f, e := s.openFile(p, syscall.O_RDONLY, 0)
		if e != nil {
			fail(w, e)
			return true
		}
		defer f.Close()
		st, e := f.Stat()
		if e != nil {
			fail(w, e)
			return true
		}
		zr, e := zip.NewReader(f, st.Size())
		if e != nil {
			fail(w, e)
			return true
		}
		if len(zr.File) > 20000 {
			fail(w, errors.New("ZIP vượt 20.000 mục"))
			return true
		}
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		if offset < 0 {
			offset = 0
		}
		type row struct {
			Name      string `json:"name"`
			Size      uint64 `json:"size"`
			Directory bool   `json:"directory"`
		}
		rows := []row{}
		var total uint64
		unsafe := false
		for i, z := range zr.File {
			if z.UncompressedSize64 > 1<<40 || total > 1<<40-z.UncompressedSize64 {
				fail(w, errors.New("ZIP quá lớn"))
				return true
			}
			total += z.UncompressedSize64
			if !safeZipName(z.Name) || z.Mode()&os.ModeSymlink != 0 {
				unsafe = true
			}
			if i >= offset && len(rows) < 128 {
				rows = append(rows, row{z.Name, z.UncompressedSize64, strings.HasSuffix(z.Name, "/")})
			}
		}
		reply(w, map[string]any{"entries": rows, "total": len(zr.File), "bytes": total, "unsafe": unsafe})
		return true
	}
	return false
}
