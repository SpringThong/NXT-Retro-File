// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"strings"
	"syscall"
	"time"
)

type fileStamp struct {
	Device, Inode  uint64
	Size, Modified int64
	Mode           os.FileMode
}

// Conflict objects are immutable after publication. A response replaces the
// pointer, so status/HTTP snapshots can encode without holding the file lock.
type FileConflict struct {
	ID           string `json:"id"`
	Source       string `json:"source"`
	Dest         string `json:"dest"`
	Size         int64  `json:"size"`
	OldSize      int64  `json:"old_size"`
	Modified     int64  `json:"modified"`
	OldModified  int64  `json:"old_modified"`
	CanOverwrite bool   `json:"can_overwrite"`
	Resolved     bool   `json:"resolved"`
	Choice       string `json:"-"`
	stamp        fileStamp
}

func stamp(info os.FileInfo) fileStamp {
	v := fileStamp{Size: info.Size(), Modified: info.ModTime().UnixNano(), Mode: info.Mode()}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		v.Device, v.Inode = uint64(st.Dev), uint64(st.Ino)
	}
	return v
}

func (s *Server) entryInfo(p string) (os.FileInfo, error) {
	d, err := s.openDir(path.Dir(p))
	if err != nil {
		return nil, err
	}
	defer d.Close()
	return os.Lstat(anchored(d, path.Base(p)))
}

func makeConflict(source, dest string, size int64, modified int64, directory bool, old os.FileInfo) *FileConflict {
	return &FileConflict{ID: randomID(), Source: source, Dest: dest, Size: size,
		OldSize: old.Size(), Modified: modified, OldModified: old.ModTime().Unix(),
		CanOverwrite: !directory && old.Mode().IsRegular(), stamp: stamp(old)}
}

func validChoice(choice string) bool {
	return choice == "overwrite" || choice == "keep" || choice == "skip"
}

// Existing containers above this app can be merged, but each child still goes
// through writable(). This permits Apps/Tools patch folders without modifying
// the running file manager or allowing a whole protected container to be moved.
func (s *Server) writableFolder(p string) error {
	if !s.protected(p) {
		return s.writable(p)
	}
	key := strings.ToLower(p)
	if key != "/" && s.appPath != "" && strings.HasPrefix(strings.ToLower(s.appPath), key+"/") {
		for _, reserved := range []string{"/.system", "/.userdata", "/.tmp_update", "/.nxtfile"} {
			if key == reserved || strings.HasPrefix(key, reserved+"/") {
				return s.writable(p)
			}
		}
		if s.disk().ReadOnly {
			return errors.New("Thẻ nhớ đang ở chế độ chỉ đọc")
		}
		return nil
	}
	return s.writable(p)
}

func (s *Server) firstConflictLocked() *FileConflict {
	for _, task := range s.tasks {
		if task.State != "canceled" && task.State != "done" && task.State != "error" && task.Conflict != nil && !task.Conflict.Resolved {
			return task.Conflict
		}
	}
	var first *FileConflict
	for _, upload := range s.uploads {
		if (upload.State == "accepted" || upload.State == "paused" || upload.State == "pending") && upload.Conflict != nil && !upload.Conflict.Resolved {
			if first == nil || upload.Conflict.ID < first.ID {
				first = upload.Conflict
			}
		}
	}
	return first
}

func (s *Server) resolveConflict(w http.ResponseWriter, r *http.Request) {
	var v struct {
		ID     string `json:"id"`
		Choice string `json:"choice"`
		All    bool   `json:"all"`
	}
	if !decode(w, r, &v) {
		return
	}
	if !validChoice(v.Choice) && v.Choice != "cancel" {
		fail(w, errors.New("Lựa chọn tệp trùng không hợp lệ"))
		return
	}
	s.mu.Lock()
	for _, task := range s.tasks {
		c := task.Conflict
		if c == nil || c.ID != v.ID || c.Resolved || task.State == "canceled" || task.State == "done" || task.State == "error" {
			continue
		}
		if v.Choice == "overwrite" && !c.CanOverwrite {
			s.mu.Unlock()
			fail(w, errors.New("Khác loại tệp/thư mục: chọn Giữ cả hai hoặc Bỏ qua"))
			return
		}
		if v.Choice == "cancel" {
			task.State = "canceled"
			task.Conflict = nil
		} else {
			next := *c
			next.Resolved, next.Choice = true, v.Choice
			task.Conflict = &next
			if v.All {
				task.Policy = v.Choice
			}
		}
		s.mu.Unlock()
		reply(w, map[string]bool{"ok": true})
		return
	}
	for _, upload := range s.uploads {
		c := upload.Conflict
		if c == nil || c.ID != v.ID || c.Resolved || (upload.State != "accepted" && upload.State != "paused") {
			continue
		}
		if v.Choice == "overwrite" && !c.CanOverwrite {
			s.mu.Unlock()
			fail(w, errors.New("Khác loại tệp/thư mục: chọn Giữ cả hai hoặc Bỏ qua"))
			return
		}
		owner := upload
		if upload.ParentID != "" {
			owner = s.uploads[upload.ParentID]
		}
		if owner == nil || (owner.State != "accepted" && owner.State != "paused") {
			break
		}
		if v.Choice == "cancel" {
			id := owner.ID
			s.mu.Unlock()
			s.controlUpload(w, id, "", "cancel", true)
			return
		}
		next := *c
		next.Resolved, next.Choice = true, v.Choice
		upload.Conflict = &next
		if v.All {
			owner.Policy = v.Choice
			if owner.BatchID != "" {
				if s.batchPolicies == nil {
					s.batchPolicies = map[string]string{}
				}
				if len(s.batchPolicies) >= 256 {
					s.batchPolicies = map[string]string{}
				}
				s.batchPolicies[owner.BatchID] = v.Choice
			}
		}
		s.mu.Unlock()
		reply(w, map[string]bool{"ok": true})
		return
	}
	s.mu.Unlock()
	fail(w, errors.New("Tệp trùng đã được xử lý hoặc tác vụ đã kết thúc"))
}

func usableChoice(choice string, canOverwrite bool) bool {
	return validChoice(choice) && (choice != "overwrite" || canOverwrite)
}

// Called without fsMu: waiting for user input must never block cancellation,
// transfer controls, or a different file operation.
func (s *Server) taskChoice(t *Task, source, dest string, info, old os.FileInfo) (string, error) {
	for {
		if err := s.checkTask(t); err != nil {
			return "", err
		}
		s.mu.Lock()
		canOverwrite := info.Mode().IsRegular() && old.Mode().IsRegular()
		if usableChoice(t.Policy, canOverwrite) {
			choice := t.Policy
			t.Conflict = nil
			s.mu.Unlock()
			return choice, nil
		}
		c := t.Conflict
		if c == nil || c.Dest != dest || c.stamp != stamp(old) {
			c = makeConflict(source, dest, info.Size(), info.ModTime().Unix(), info.IsDir(), old)
			t.Conflict = c
		}
		if c.Resolved {
			choice := c.Choice
			s.mu.Unlock()
			return choice, nil
		}
		s.mu.Unlock()
		time.Sleep(40 * time.Millisecond)
	}
}

func (s *Server) skipTree(src string, t *Task) error {
	count := 0
	n, err := s.sizeTree(src, &count)
	if err != nil {
		return err
	}
	s.addBytes(t, n)
	s.mu.Lock()
	t.Skipped += count
	s.mu.Unlock()
	return nil
}

var errTargetChanged = errors.New("Đích đã thay đổi; kiểm tra lại lựa chọn")

func syncDirectory(d *os.File) error {
	err := d.Sync()
	if err == syscall.EINVAL || err == syscall.ENOTSUP {
		return nil
	}
	return err
}

// Commit a complete sibling staging file (copy) or the source itself (move).
// Checks and the final rename use held directory descriptors. Replacing a file
// never unlinks/truncates the old file before the new inode is ready.
func (s *Server) commitTransfer(src, dest string, expected *fileStamp, t *Task, preserve bool, origin string, original fileStamp) error {
	if s.beforeFileCommit != nil {
		s.beforeFileCommit(dest)
	}
	s.fsMu.Lock()
	defer s.fsMu.Unlock()
	if err := s.writable(dest); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if t.State == "canceled" {
		return errors.New("Đã hủy tác vụ")
	}
	if t.State == "paused" {
		return errTargetChanged
	}
	currentSource, sourceErr := s.entryInfo(origin)
	if sourceErr != nil || stamp(currentSource) != original {
		return errors.New("Tệp nguồn đã thay đổi trong lúc chép; giữ nguyên tệp cũ ở đích")
	}
	from, err := s.openDir(path.Dir(src))
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := s.openDir(path.Dir(dest))
	if err != nil {
		return err
	}
	defer to.Close()
	old, err := os.Lstat(anchored(to, path.Base(dest)))
	if expected == nil {
		if err == nil {
			return errTargetChanged
		}
		if !os.IsNotExist(err) {
			return err
		}
	} else {
		if err != nil || stamp(old) != *expected || !old.Mode().IsRegular() {
			return errTargetChanged
		}
		if preserve {
			file, e := s.openFile(src, syscall.O_RDONLY, 0)
			if e != nil {
				return e
			}
			e = file.Chmod(old.Mode().Perm())
			if e == nil {
				e = file.Sync()
			}
			file.Close()
			if e != nil {
				return e
			}
		}
	}
	if expected == nil {
		err = renameNoReplace(from, path.Base(src), to, path.Base(dest))
	} else {
		err = syscall.Renameat(int(from.Fd()), path.Base(src), int(to.Fd()), path.Base(dest))
	}
	if err != nil {
		return err
	}
	return syncDirectory(to)
}

func (s *Server) transferNode(src, dest string, t *Task) error {
	if err := s.checkTask(t); err != nil {
		return err
	}
	info, err := s.entryInfo(src)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() && !info.IsDir() {
		return errors.New("Không sao chép liên kết hoặc tệp đặc biệt")
	}
	stage := ""
	defer func() {
		if stage != "" {
			s.removeTree(stage)
		}
	}()
	for {
		if err = s.checkTask(t); err != nil {
			return err
		}
		old, e := s.entryInfo(dest)
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		if e == nil && os.SameFile(info, old) {
			return errors.New("Nguồn và đích là cùng một tệp hoặc thư mục")
		}
		if info.IsDir() && (os.IsNotExist(e) || old.IsDir()) {
			if err = s.writableFolder(dest); err != nil {
				return err
			}
			if os.IsNotExist(e) {
				s.fsMu.Lock()
				err = s.mkdirInternal(dest)
				s.fsMu.Unlock()
				if errors.Is(err, syscall.EEXIST) {
					continue
				}
				if err != nil {
					return err
				}
			}
			dir, e := s.openDir(src)
			if e != nil {
				return e
			}
			entries, e := dir.ReadDir(-1)
			dir.Close()
			if e != nil {
				return e
			}
			for _, child := range entries {
				if err = s.transferNode(path.Join(src, child.Name()), path.Join(dest, child.Name()), t); err != nil {
					return err
				}
			}
			if t.Op == "move" {
				d, e := s.openDir(src)
				if e != nil {
					return e
				}
				remaining, e := d.ReadDir(1)
				d.Close()
				if len(remaining) == 0 {
					parent, e := s.openDir(path.Dir(src))
					if e != nil {
						return e
					}
					e = os.Remove(anchored(parent, path.Base(src)))
					parent.Close()
					if e != nil && !errors.Is(e, syscall.ENOTEMPTY) {
						return e
					}
				}
			}
			return nil
		}
		var expected *fileStamp
		if e == nil {
			choice, err := s.taskChoice(t, src, dest, info, old)
			if err != nil {
				return err
			}
			if choice == "skip" {
				return s.skipTree(src, t)
			}
			if choice == "keep" {
				s.fsMu.Lock()
				name, err := s.unique(path.Dir(dest), path.Base(dest))
				s.fsMu.Unlock()
				if err != nil {
					return err
				}
				dest = path.Join(path.Dir(dest), name)
				continue
			}
			v := stamp(old)
			expected = &v
		}
		if info.IsDir() {
			continue
		}
		if err = s.writable(dest); err != nil {
			return err
		}
		if t.Op == "move" && stage == "" {
			// A staging copy preserves the source permissions on a failed move,
			// while the destination keeps its existing executable bits on replace.
			if expected == nil || info.Mode().Perm() == expected.Mode.Perm() {
				err = s.commitTransfer(src, dest, expected, t, false, src, stamp(info))
				if err == errTargetChanged {
					continue
				}
				if err == nil {
					s.addBytes(t, info.Size())
				}
				return err
			}
		}
		if stage == "" {
			stage = path.Join(path.Dir(dest), ".nxt-copy-"+t.ID+"-"+randomID()[:8])
			if err = s.copyTree(src, stage, t); err != nil {
				return err
			}
			after, e := s.entryInfo(src)
			if e != nil || stamp(after) != stamp(info) {
				return errors.New("Tệp nguồn đã thay đổi trong lúc chép; giữ nguyên tệp cũ ở đích")
			}
		}
		err = s.commitTransfer(stage, dest, expected, t, true, src, stamp(info))
		if err == errTargetChanged {
			continue
		}
		if err != nil {
			return err
		}
		stage = ""
		if t.Op == "move" {
			current, e := s.entryInfo(src)
			if e != nil || stamp(current) != stamp(info) {
				return errors.New("Đã chép đủ nhưng nguồn đã thay đổi; giữ nguyên tệp nguồn")
			}
			if err = s.removeTree(src); err != nil {
				return fmt.Errorf("Đã chép đủ nhưng chưa xóa được nguồn: %w", err)
			}
		}
		return nil
	}
}
