// SPDX-License-Identifier: MIT
package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type Task struct {
	PurgeIDs []string     `json:"-"`
	Install  *InstallPlan `json:"-"`
	Restore  *AppBackup   `json:"-"`
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Detail   string       `json:"detail"`
	State    string       `json:"state"`
	Total    int64        `json:"total"`
	Done     int64        `json:"done"`
	Error    string       `json:"error,omitempty"`
	Started  int64        `json:"started"`
	Reserved int64        `json:"-"`
	Paths    []string     `json:"-"`
	Dest     string       `json:"-"`
	Op       string       `json:"-"`
}
type Trash struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Original string `json:"original"`
	Deleted  int64  `json:"deleted"`
}
type Scan struct {
	Counts   [6]int64 `json:"counts"`
	Bytes    [6]int64 `json:"bytes"`
	Complete bool     `json:"complete"`
	Files    int64    `json:"files"`
}

func (s *Server) addBytes(t *Task, n int64) {
	s.mu.Lock()
	t.Done += n
	if t.Reserved >= n {
		t.Reserved -= n
	}
	s.mu.Unlock()
}
func (s *Server) checkTask(t *Task) error {
	for {
		s.mu.Lock()
		state := t.State
		s.mu.Unlock()
		if state == "canceled" {
			return errors.New("Đã hủy tác vụ")
		}
		select {
		case <-s.stop:
			return errors.New("Ứng dụng đã đóng")
		default:
		}
		if state != "paused" {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}
func (s *Server) enqueue(t *Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.tasks) > 64 {
		kept := []*Task{}
		for _, x := range s.tasks {
			if x.State == "running" || x.State == "paused" || x.State == "queued" || len(kept) < 32 {
				kept = append(kept, x)
			}
		}
		s.tasks = kept
	}
	select {
	case s.jobs <- t:
		s.tasks = append([]*Task{t}, s.tasks...)
		return nil
	default:
		return errors.New("Hàng đợi tác vụ đã đầy")
	}
}
func (s *Server) queueCopy(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Paths []string `json:"paths"`
		Dest  string   `json:"dest"`
		Move  bool     `json:"move"`
	}
	if !decode(w, r, &v) {
		return
	}
	if len(v.Paths) == 0 || len(v.Paths) > 128 {
		fail(w, errors.New("Chọn từ 1 đến 128 mục"))
		return
	}
	dest, e := cleanPath(v.Dest)
	if e != nil {
		fail(w, e)
		return
	}
	dir, e := s.openDir(dest)
	if e != nil {
		fail(w, e)
		return
	}
	dir.Close()
	clean := []string{}
	for _, p := range v.Paths {
		p, e = cleanPath(p)
		if e != nil {
			fail(w, e)
			return
		}
		if e = s.writable(p); e != nil {
			fail(w, e)
			return
		}
		if dest == p || strings.HasPrefix(dest, p+"/") || path.Dir(p) == dest {
			fail(w, errors.New("Đích trùng nguồn hoặc nằm trong nguồn"))
			return
		}
		if e = s.writable(path.Join(dest, path.Base(p))); e != nil {
			fail(w, e)
			return
		}
		seen := false
		for _, q := range clean {
			if p == q || strings.HasPrefix(p, q+"/") {
				seen = true
			}
		}
		if !seen {
			out := clean[:0]
			for _, q := range clean {
				if !strings.HasPrefix(q, p+"/") {
					out = append(out, q)
				}
			}
			clean = append(out, p)
		}
	}
	op := "copy"
	name := "Chép"
	if v.Move {
		op = "move"
		name = "Di chuyển"
	}
	t := &Task{ID: randomID(), Name: fmt.Sprintf("%s %d mục", name, len(clean)), Detail: "→ " + dest, State: "queued", Paths: clean, Dest: dest, Op: op}
	if e = s.enqueue(t); e != nil {
		fail(w, e)
		return
	}
	reply(w, map[string]string{"id": t.ID})
}
func (s *Server) queueExtract(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Path string `json:"path"`
		Dest string `json:"dest"`
	}
	if !decode(w, r, &v) {
		return
	}
	p, e := cleanPath(v.Path)
	if e != nil || s.forbiddenRead(p) {
		fail(w, errors.New("Nguồn ZIP/RAR không hợp lệ"))
		return
	}
	dest, e := cleanPath(v.Dest)
	if e != nil {
		fail(w, e)
		return
	}
	if e = s.writable(path.Join(dest, "ZIP")); e != nil {
		fail(w, e)
		return
	}
	t := &Task{ID: randomID(), Name: "Giải nén " + path.Base(p), Detail: "→ " + dest, State: "queued", Paths: []string{p}, Dest: dest, Op: "extract"}
	if e = s.enqueue(t); e != nil {
		fail(w, e)
		return
	}
	reply(w, map[string]string{"id": t.ID})
}
func (s *Server) runJobs() {
	defer close(s.jobsDone)
	for {
		select {
		case <-s.stop:
			return
		case t := <-s.jobs:
			s.mu.Lock()
			if t.State == "canceled" {
				s.mu.Unlock()
				continue
			}
			if t.State != "paused" {
				t.State = "running"
			}
			t.Started = time.Now().Unix()
			s.mu.Unlock()
			var err error
			if t.Op == "trash" {
				err = s.trashJob(t)
			} else if t.Op == "delete" || t.Op == "purge" {
				err = s.deleteJob(t)
			} else if t.Op == "install" {
				err = s.installJob(t)
			} else if t.Op == "rollback" {
				err = s.rollbackJob(t)
			} else if t.Op == "extract" {
				err = s.extract(t)
			} else {
				err = s.copyJob(t)
			}
			s.mu.Lock()
			t.Reserved = 0
			if t.State == "canceled" {
				// A cancel received after the last chunk must remain terminal.
				t.Error = ""
			} else if err != nil {
				t.State = "error"
				t.Error = err.Error()
			} else {
				t.State = "done"
				t.Done = t.Total
			}
			s.mu.Unlock()
			if err == nil {
				s.touch()
			}
		}
	}
}
func (s *Server) copyJob(t *Task) error {
	sizes := []int64{}
	var total int64
	count := 0
	for _, p := range t.Paths {
		if e := s.checkTask(t); e != nil {
			return e
		}
		n, e := s.sizeTree(p, &count)
		if e != nil {
			return e
		}
		sizes = append(sizes, n)
		total += n
	}
	s.mu.Lock()
	t.Total = total
	s.mu.Unlock()
	disk := s.disk()
	if disk.ReadOnly {
		return errors.New("Thẻ chỉ đọc")
	}
	if t.Op == "copy" {
		if uint64(total) > disk.Available {
			return errors.New("Không đủ dung lượng ở đích")
		}
		s.mu.Lock()
		t.Reserved = total
		s.mu.Unlock()
	}
	for i, p := range t.Paths {
		if e := s.checkTask(t); e != nil {
			return e
		}
		s.fsMu.Lock()
		name, e := s.unique(t.Dest, path.Base(p))
		s.fsMu.Unlock()
		if e != nil {
			return e
		}
		if t.Op == "move" {
			s.fsMu.Lock()
			a, e := s.openDir(path.Dir(p))
			if e == nil {
				b, be := s.openDir(t.Dest)
				if be != nil {
					e = be
				} else {
					e = renameNoReplace(a, path.Base(p), b, name)
					b.Close()
				}
				a.Close()
			}
			s.fsMu.Unlock()
			if e != nil {
				return e
			}
			s.addBytes(t, sizes[i])
			continue
		}
		temp := path.Join(t.Dest, ".nxt-copy-"+t.ID)
		if e = s.copyTree(p, temp, t); e != nil {
			s.removeTree(temp)
			return e
		}
		if e = s.checkTask(t); e != nil {
			s.removeTree(temp)
			return e
		}
		s.fsMu.Lock()
		a, e := s.openDir(t.Dest)
		if e == nil {
			name, e = s.unique(t.Dest, path.Base(p))
			if e == nil {
				e = renameNoReplace(a, path.Base(temp), a, name)
			}
			a.Close()
		}
		s.fsMu.Unlock()
		if e != nil {
			s.removeTree(temp)
			return e
		}
	}
	return nil
}
func (s *Server) extract(t *Task) error {
	if strings.EqualFold(path.Ext(t.Paths[0]), ".rar") {
		return s.extractRAR(t)
	}
	f, e := s.openFile(t.Paths[0], syscall.O_RDONLY, 0)
	if e != nil {
		return e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return e
	}
	zr, e := zip.NewReader(f, st.Size())
	if e != nil {
		return e
	}
	if len(zr.File) > 20000 {
		return errors.New("ZIP vượt 20.000 mục của v1.0")
	}
	var total uint64
	for _, z := range zr.File {
		if !safeZipName(z.Name) || z.Mode()&os.ModeSymlink != 0 {
			return errors.New("ZIP chứa đường dẫn hoặc liên kết không an toàn")
		}
		if z.UncompressedSize64 > 1<<40 || total > 1<<40-z.UncompressedSize64 {
			return errors.New("ZIP quá lớn")
		}
		total += z.UncompressedSize64
	}
	disk := s.disk()
	if disk.ReadOnly || total > disk.Available {
		return errors.New("Không đủ chỗ cho dữ liệu sau giải nén")
	}
	s.mu.Lock()
	t.Total = int64(total)
	t.Reserved = int64(total)
	s.mu.Unlock()
	temp := path.Join(t.Dest, ".nxt-unzip-"+t.ID)
	if e = s.mkdirInternal(temp); e != nil {
		return e
	}
	success := false
	defer func() {
		if !success {
			s.removeTree(temp)
		}
	}()
	for _, z := range zr.File {
		if e = s.checkTask(t); e != nil {
			return e
		}
		n := strings.TrimSuffix(z.Name, "/")
		dest := path.Join(temp, n)
		parts := strings.Split(n, "/")
		upto := len(parts) - 1
		if z.FileInfo().IsDir() {
			upto = len(parts)
		}
		dir := temp
		for _, part := range parts[:upto] {
			dir = path.Join(dir, part)
			e = s.mkdirInternal(dir)
			if e != nil && e != syscall.EEXIST {
				return e
			}
			d, e := s.openDir(dir)
			if e != nil {
				return e
			}
			d.Close()
		}
		if z.FileInfo().IsDir() {
			continue
		}
		in, e := z.Open()
		if e != nil {
			return e
		}
		out, e := s.openFile(dest, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL, 0644)
		if e != nil {
			in.Close()
			return e
		}
		buf := make([]byte, 256*1024)
		var written int64
		for {
			if e = s.checkTask(t); e != nil {
				break
			}
			var n int
			n, e = in.Read(buf)
			if n > 0 {
				if written+int64(n) > int64(z.UncompressedSize64) {
					e = errors.New("ZIP sai dung lượng")
					break
				}
				_, er := out.Write(buf[:n])
				if er != nil {
					e = er
					break
				}
				written += int64(n)
				s.addBytes(t, int64(n))
			}
			if e == io.EOF {
				e = nil
				break
			}
			if e != nil {
				break
			}
		}
		in.Close()
		if e == nil {
			e = out.Sync()
		}
		out.Close()
		if e != nil {
			return e
		}
		if written != int64(z.UncompressedSize64) {
			return errors.New("ZIP thiếu dữ liệu")
		}
	}
	s.fsMu.Lock()
	defer s.fsMu.Unlock()
	name, e := s.unique(t.Dest, strings.TrimSuffix(path.Base(t.Paths[0]), path.Ext(t.Paths[0])))
	if e != nil {
		return e
	}
	d, e := s.openDir(t.Dest)
	if e != nil {
		return e
	}
	defer d.Close()
	if e = renameNoReplace(d, path.Base(temp), d, name); e != nil {
		return e
	}
	success = true
	return nil
}
func safeZipName(n string) bool {
	if n == "" || strings.HasPrefix(n, "/") || strings.ContainsAny(n, "\\\x00") {
		return false
	}
	n = strings.TrimSuffix(n, "/")
	for _, p := range strings.Split(n, "/") {
		if validName(p) != nil || strings.Contains(p, ":") {
			return false
		}
	}
	return true
}
func (s *Server) trashOne(p string) error {
	p, e := cleanPath(p)
	if e != nil {
		return e
	}
	if e = s.writable(p); e != nil {
		return e
	}
	s.fsMu.Lock()
	defer s.fsMu.Unlock()
	a, e := s.openDir(path.Dir(p))
	if e != nil {
		return e
	}
	defer a.Close()
	b, e := s.openDir("/.nxtfile/trash")
	if e != nil {
		return e
	}
	defer b.Close()
	id := randomID()
	record := Trash{id, path.Base(p), p, time.Now().Unix()}
	s.mu.Lock()
	next := append(append([]Trash{}, s.trash...), record)
	e = atomicJSON(filepath.Join(s.data, "trash.json"), next)
	if e == nil {
		s.trash = next
	}
	s.mu.Unlock()
	if e != nil {
		return e
	}
	if e = renameNoReplace(a, path.Base(p), b, id); e != nil {
		s.mu.Lock()
		for i, x := range s.trash {
			if x.ID == id {
				s.trash = append(s.trash[:i], s.trash[i+1:]...)
				break
			}
		}
		atomicJSON(filepath.Join(s.data, "trash.json"), s.trash)
		s.mu.Unlock()
		return e
	}
	return nil
}
func (s *Server) restore(id string) error {
	if !validID(id) {
		return errors.New("Mã thùng rác không hợp lệ")
	}
	s.fsMu.Lock()
	defer s.fsMu.Unlock()
	s.mu.Lock()
	var record Trash
	idx := -1
	for i, t := range s.trash {
		if t.ID == id {
			record = t
			idx = i
			break
		}
	}
	s.mu.Unlock()
	if idx < 0 {
		return errors.New("Không tìm thấy mục trong thùng rác")
	}
	if e := s.writable(record.Original); e != nil {
		return e
	}
	a, e := s.openDir("/.nxtfile/trash")
	if e != nil {
		return e
	}
	defer a.Close()
	b, e := s.openDir(path.Dir(record.Original))
	if e != nil {
		return e
	}
	defer b.Close()
	if e = renameNoReplace(a, id, b, record.Name); e != nil {
		return fmt.Errorf("Không khôi phục: tên đã có hoặc thư mục cũ không còn (%w)", e)
	}
	s.mu.Lock()
	s.trash = append(s.trash[:idx], s.trash[idx+1:]...)
	atomicJSON(filepath.Join(s.data, "trash.json"), s.trash)
	s.mu.Unlock()
	return nil
}
func (s *Server) scanStorage() {
	if !s.waitForStorageIdle() {
		return
	}
	scan := Scan{}
	count := 0
	visited := 0
	filepath.WalkDir(s.root, func(p string, de os.DirEntry, e error) error {
		select {
		case <-s.stop:
			return filepath.SkipAll
		default:
		}
		visited++
		if visited%128 == 0 && !s.waitForStorageIdle() {
			return filepath.SkipAll
		}
		if e != nil {
			return nil
		}
		rel, _ := filepath.Rel(s.root, p)
		virtual := "/" + filepath.ToSlash(rel)
		if de.IsDir() {
			if p != s.root && (strings.HasPrefix(de.Name(), ".") || s.forbiddenRead(virtual)) {
				return filepath.SkipDir
			}
			return nil
		}
		if de.Type()&os.ModeSymlink != 0 {
			return nil
		}
		st, e := de.Info()
		if e != nil || !st.Mode().IsRegular() {
			return nil
		}
		k := kind(de.Name(), false)
		index := 5
		switch k {
		case "audio":
			index = 0
		case "video":
			index = 1
		case "book":
			index = 2
		case "game":
			index = 3
		case "save":
			index = 4
		}
		for homeIndex, folder := range []string{"/Music/", "/Movies/", "/Books/", "/Roms/", "/Saves/", "/Downloads/"} {
			if strings.HasPrefix(strings.ToLower(virtual), strings.ToLower(folder)) {
				scan.Counts[homeIndex]++
				break
			}
		}
		scan.Bytes[index] += st.Size()
		scan.Files++
		count++
		if count%256 == 0 {
			s.mu.Lock()
			s.scan = scan
			s.mu.Unlock()
			time.Sleep(5 * time.Millisecond)
		}
		return nil
	})
	scan.Complete = true
	s.mu.Lock()
	s.scan = scan
	s.mu.Unlock()
}

// Counting the whole card competes with receiving/copying for the same SD.
// Pause this optional background work while user data is moving; cancellation
// and shutdown stay responsive because no application mutex is held here.
func (s *Server) waitForStorageIdle() bool {
	for {
		s.mu.Lock()
		busy := false
		for _, u := range s.uploads {
			if u.State == "accepted" && (u.Busy || u.Offset < u.Size) {
				busy = true
				break
			}
		}
		if !busy {
			for _, t := range s.tasks {
				if t.State == "running" || t.State == "queued" {
					busy = true
					break
				}
			}
		}
		s.mu.Unlock()
		if !busy {
			return true
		}
		select {
		case <-s.stop:
			return false
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// Retain a JSON import reference for source-level schema checks.
var _ = json.Valid

func (s *Server) touch() {
	s.mu.Lock()
	s.revision++
	s.mu.Unlock()
	select {
	case s.scanRequest <- struct{}{}:
	default:
	}
}
func (s *Server) scanLoop() {
	s.scanStorage()
	for {
		select {
		case <-s.stop:
			return
		case <-s.scanRequest:
			select {
			case <-s.stop:
				return
			case <-time.After(2 * time.Second):
			}
			s.scanStorage()
		}
	}
}
