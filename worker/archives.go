// SPDX-License-Identifier: MIT
package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"github.com/nwaples/rardecode/v2"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"
)

// The RAR reader may only reopen the already validated inode; it cannot probe
// adjacent volumes or follow archive-supplied paths on the host filesystem.
type pinnedRAR struct{ file *os.File }

func (p pinnedRAR) Open(name string) (fs.File, error) {
	if name != "archive.rar" {
		return nil, os.ErrNotExist
	}
	return os.Open(fmt.Sprintf("/proc/self/fd/%d", p.file.Fd()))
}

type ArchiveItem struct {
	Name      string `json:"name"`
	Size      uint64 `json:"size"`
	Directory bool   `json:"directory"`
	Encrypted bool   `json:"encrypted,omitempty"`
	Unsafe    bool   `json:"unsafe,omitempty"`
}

func (s *Server) archiveIndex(p string) ([]ArchiveItem, uint64, string, error) {
	f, e := s.openFile(p, syscall.O_RDONLY, 0)
	if e != nil {
		return nil, 0, "", e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, 0, "", e
	}
	var items []ArchiveItem
	var total uint64
	format := "ZIP"
	if strings.EqualFold(path.Ext(p), ".rar") {
		format = "RAR"
		files, e := rardecode.List("archive.rar", rardecode.FileSystem(pinnedRAR{f}), rardecode.MaxDictionarySize(64<<20))
		if e != nil {
			return nil, 0, format, fmt.Errorf("Không đọc được RAR: %w", e)
		}
		if len(files) > 20000 {
			return nil, 0, format, errors.New("RAR vượt 20.000 mục")
		}
		for _, h := range files {
			if h.UnKnownSize || h.UnPackedSize < 0 {
				return nil, 0, format, errors.New("RAR không ghi rõ dung lượng tệp")
			}
			items = append(items, ArchiveItem{h.Name, uint64(h.UnPackedSize), h.IsDir, h.Encrypted, !safeZipName(h.Name) || h.LinkType != rardecode.LinkTypeNone || h.Mode()&os.ModeSymlink != 0})
		}
	} else {
		z, e := zip.NewReader(f, st.Size())
		if e != nil {
			return nil, 0, format, e
		}
		if len(z.File) > 20000 {
			return nil, 0, format, errors.New("ZIP vượt 20.000 mục")
		}
		for _, h := range z.File {
			items = append(items, ArchiveItem{h.Name, h.UncompressedSize64, h.FileInfo().IsDir(), h.Flags&1 != 0, !safeZipName(h.Name) || h.Mode()&os.ModeSymlink != 0})
		}
	}
	seen := map[string]bool{}
	for i, a := range items {
		if a.Size > 1<<40 || total > (1<<40)-a.Size {
			return nil, 0, format, errors.New("Lưu trữ quá lớn")
		}
		total += a.Size
		key := strings.ToLower(strings.TrimSuffix(a.Name, "/"))
		if seen[key] && !a.Directory {
			items[i].Unsafe = true
		}
		seen[key] = true
	}
	return items, total, format, nil
}
func (s *Server) archiveRoutes(w http.ResponseWriter, r *http.Request) bool {
	if (r.URL.Path != "/native/archive/list" && r.URL.Path != "/native/zip/list") || r.Method != "GET" {
		return false
	}
	p, e := cleanPath(r.URL.Query().Get("path"))
	if e != nil || s.forbiddenRead(p) {
		fail(w, errors.New("Tệp lưu trữ không hợp lệ"))
		return true
	}
	items, total, format, e := s.archiveIndex(p)
	if e != nil {
		fail(w, e)
		return true
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		offset = 0
	}
	if offset > len(items) {
		offset = len(items)
	}
	end := offset + 128
	if end > len(items) {
		end = len(items)
	}
	unsafe := false
	for _, a := range items {
		unsafe = unsafe || a.Unsafe
	}
	reply(w, map[string]any{"entries": items[offset:end], "total": len(items), "bytes": total, "format": format, "unsafe": unsafe})
	return true
}
func (s *Server) extractRAR(t *Task) (err error) {
	p := t.Paths[0]
	items, total, _, e := s.archiveIndex(p)
	if e != nil {
		return e
	}
	for _, a := range items {
		if a.Unsafe {
			return errors.New("RAR chứa đường dẫn, liên kết hoặc tên trùng không an toàn")
		}
		if a.Encrypted {
			return errors.New("RAR có mật khẩu; v1.0 cần bản đã bỏ mật khẩu")
		}
	}
	disk := s.disk()
	if disk.ReadOnly || total > disk.Available {
		return errors.New("Không đủ dung lượng giải nén RAR")
	}
	s.mu.Lock()
	t.Total = int64(total)
	t.Reserved = int64(total)
	s.mu.Unlock()
	f, e := s.openFile(p, syscall.O_RDONLY, 0)
	if e != nil {
		return e
	}
	defer f.Close()
	reader, e := rardecode.NewReader(f, rardecode.MaxDictionarySize(64<<20))
	if e != nil {
		return e
	}
	temp := path.Join(t.Dest, ".nxt-unrar-"+t.ID)
	if e = s.mkdirInternal(temp); e != nil {
		return e
	}
	success := false
	defer func() {
		if !success {
			s.removeTree(temp)
		}
	}()
	buf := make([]byte, 256*1024)
	for i, expected := range items {
		if e = s.checkTask(t); e != nil {
			return e
		}
		h, e := reader.Next()
		if e != nil {
			return e
		}
		if h.Name != expected.Name || h.IsDir != expected.Directory || h.UnPackedSize < 0 || uint64(h.UnPackedSize) != expected.Size || h.LinkType != rardecode.LinkTypeNone {
			return errors.New("RAR thay đổi trong lúc đọc")
		}
		dest := path.Join(temp, strings.TrimSuffix(h.Name, "/"))
		if h.IsDir {
			if e = s.ensureDirs(dest); e != nil {
				return e
			}
			continue
		}
		if e = s.ensureDirs(path.Dir(dest)); e != nil {
			return e
		}
		out, e := s.openFile(dest, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL, 0644)
		if e != nil {
			return e
		}
		var written int64
		for {
			if e = s.checkTask(t); e != nil {
				break
			}
			var n int
			n, e = reader.Read(buf)
			if n > 0 {
				if written+int64(n) > h.UnPackedSize {
					e = errors.New("RAR sai dung lượng")
					break
				}
				var k int
				k, err = out.Write(buf[:n])
				if err != nil {
					e = err
					break
				}
				if k != n {
					e = io.ErrShortWrite
					break
				}
				written += int64(k)
				s.addBytes(t, int64(k))
			}
			if e == io.EOF {
				e = nil
				break
			}
			if e != nil {
				break
			}
		}
		if e == nil && written != h.UnPackedSize {
			e = io.ErrUnexpectedEOF
		}
		if e == nil {
			e = out.Sync()
		}
		out.Close()
		if e != nil {
			return fmt.Errorf("%s: %w", h.Name, e)
		}
		s.mu.Lock()
		t.Detail = fmt.Sprintf("%d/%d · %s", i+1, len(items), h.Name)
		s.mu.Unlock()
	}
	if _, e = reader.Next(); e != io.EOF {
		return errors.New("Số tệp RAR thay đổi")
	}
	s.fsMu.Lock()
	defer s.fsMu.Unlock()
	name, e := s.unique(t.Dest, strings.TrimSuffix(path.Base(p), path.Ext(p)))
	if e != nil {
		return e
	}
	if e = s.moveInternal(temp, path.Join(t.Dest, name)); e != nil {
		return e
	}
	success = true
	return nil
}
