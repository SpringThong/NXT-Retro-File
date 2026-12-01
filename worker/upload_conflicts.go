// SPDX-License-Identifier: MIT
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"syscall"
	"time"
)

func uploadBatch(r *http.Request, batch string) string {
	if batch == "" || len(batch) > 80 {
		return ""
	}
	for _, c := range batch {
		if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_", c) {
			return ""
		}
	}
	if cookie, err := r.Cookie("nxt_session"); err == nil {
		return cookie.Value + ":" + batch
	}
	return ""
}

// Return a choice only for the exact file that was shown. Destructive policy
// is scoped to this approved folder/batch and is deliberately not persisted.
func (s *Server) uploadChoiceLocked(u *Upload, old os.FileInfo) string {
	owner := u
	if u.ParentID != "" {
		owner = s.uploads[u.ParentID]
	}
	if owner == nil {
		return ""
	}
	policy := owner.Policy
	if policy == "" && owner.BatchID != "" {
		policy = s.batchPolicies[owner.BatchID]
	}
	canOverwrite := old.Mode().IsRegular()
	if c := u.Conflict; c != nil && c.Resolved && c.Dest == path.Join(u.Dest, u.Name) {
		if c.Choice == "skip" || c.Choice == "keep" || c.stamp == stamp(old) {
			return c.Choice
		}
	}
	if usableChoice(policy, canOverwrite) {
		u.Conflict = nil
		return policy
	}
	dest := path.Join(u.Dest, u.Name)
	c := u.Conflict
	if c == nil || c.Dest != dest || c.stamp != stamp(old) {
		source := u.Name
		if u.Relative != "" {
			source = u.Relative
		}
		c = makeConflict(source, dest, u.Size, u.Updated, false, old)
		u.Conflict = c
	}
	if c.Resolved {
		return c.Choice
	}
	return ""
}

func (s *Server) finishUpload(w http.ResponseWriter, r *http.Request, u *Upload) {
	f, err := s.openFile("/.nxtfile/staging/"+u.ID+".part", syscall.O_RDWR, 0)
	digest := ""
	mode := os.FileMode(0644)
	if f != nil {
		info, e := f.Stat()
		if e != nil || info.Size() != u.Size {
			err = errors.New("Kích thước tệp không khớp")
		}
		if err == nil {
			err = f.Sync()
		}
		if err == nil && r.URL.Query().Get("sha256") == "1" {
			h := sha256.New()
			_, err = io.CopyBuffer(h, f, make([]byte, 1024*1024))
			digest = hex.EncodeToString(h.Sum(nil))
		}
		var head [4]byte
		if _, e := f.ReadAt(head[:], 0); e == nil && string(head[:]) == "\x7fELF" {
			mode = 0755
		}
		if strings.EqualFold(path.Ext(u.Name), ".sh") {
			mode = 0755
		}
		f.Close()
	}
	s.fsMu.Lock()
	if err == nil {
		err = s.writable(path.Join(u.Dest, u.Name))
	}
	s.mu.Lock()
	if u.State != "accepted" && err == nil {
		err = errors.New("Đã dừng nhận tệp")
	}
	name, choice := u.Name, ""
	var old os.FileInfo
	if err == nil && u.Conflict != nil && u.Conflict.Resolved && u.Conflict.Choice == "skip" {
		choice = "skip"
	}
	if err == nil && choice != "skip" {
		var e error
		old, e = s.entryInfo(path.Join(u.Dest, name))
		if e != nil && !os.IsNotExist(e) {
			err = e
		}
		if e == nil {
			choice = s.uploadChoiceLocked(u, old)
			if choice == "" {
				u.Busy = false
				out := *u
				s.mu.Unlock()
				s.fsMu.Unlock()
				reply(w, out)
				return
			}
			if choice == "keep" {
				name, err = s.unique(u.Dest, name)
			}
			if choice == "overwrite" {
				mode = old.Mode().Perm()
			}
		}
	}
	if err == nil && choice == "skip" {
		d, e := s.openDir("/.nxtfile/staging")
		if e == nil {
			e = syscall.Unlinkat(int(d.Fd()), u.ID+".part")
			d.Close()
		}
		err = e
	} else if err == nil {
		in, e := s.openFile("/.nxtfile/staging/"+u.ID+".part", syscall.O_RDWR, 0)
		if e == nil {
			e = in.Chmod(mode)
			if e == nil {
				e = in.Sync()
			}
			in.Close()
		}
		if e == nil {
			from, fromErr := s.openDir("/.nxtfile/staging")
			if fromErr != nil {
				e = fromErr
			} else {
				to, toErr := s.openDir(u.Dest)
				if toErr != nil {
					e = toErr
				} else {
					if choice == "overwrite" {
						current, statErr := os.Lstat(anchored(to, name))
						if statErr != nil || stamp(current) != stamp(old) {
							e = errTargetChanged
						} else {
							e = syscall.Renameat(int(from.Fd()), u.ID+".part", int(to.Fd()), name)
						}
					} else {
						e = renameNoReplace(from, u.ID+".part", to, name)
					}
					if e == nil {
						e = syncDirectory(to)
					}
					to.Close()
				}
				from.Close()
			}
		}
		err = e
	}
	u.Busy = false
	if err == nil {
		u.State, u.Name, u.SHA256, u.Error, u.Conflict = "done", name, digest, "", nil
		detail := "Đã nhận vào " + u.Dest
		if choice == "skip" {
			u.State = "skipped"
			u.SHA256 = ""
			detail = "Đã bỏ qua, giữ nguyên tệp cũ"
		}
		s.tasks = append([]*Task{{ID: u.ID, Name: u.Name, Detail: detail, State: "done", Total: u.Size, Done: u.Size, Started: time.Now().Unix(), Skipped: map[bool]int{true: 1}[choice == "skip"]}}, s.tasks...)
	} else if u.State == "accepted" {
		u.Error = err.Error()
	}
	if len(s.tasks) > 96 {
		s.tasks = s.tasks[:96]
	}
	s.persistUploadsLocked(u)
	out := *u
	s.mu.Unlock()
	s.fsMu.Unlock()
	if err != nil {
		fail(w, err)
		return
	}
	s.touch()
	reply(w, out)
}
