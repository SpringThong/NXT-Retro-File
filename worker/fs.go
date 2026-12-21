// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"
)

type Entry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	// Locked entries are listed by name only; reads and writes stay refused.
	Locked bool `json:"locked,omitempty"`
}
type ListOptions struct {
	Order         string
	Offset, Limit int
	Folders       bool // directories only, for destination pickers
	Hidden        bool // include dot files and dot folders
}
type Disk struct {
	Total     uint64 `json:"total"`
	Free      uint64 `json:"free"`
	Available uint64 `json:"available"`
	ReadOnly  bool   `json:"readonly"`
}

func validName(n string) error {
	if !utf8.ValidString(n) || n == "" || n == "." || n == ".." || len(n) > 255 || strings.ContainsAny(n, "/\\\x00\r\n") {
		return errors.New("Tên tệp không hợp lệ")
	}
	for _, r := range n {
		if r < 32 {
			return errors.New("Tên tệp chứa ký tự điều khiển")
		}
	}
	return nil
}
func cleanPath(p string) (string, error) {
	if len(p) > 4000 || strings.ContainsRune(p, 0) || strings.Contains(p, "\\") {
		return "", errors.New("Đường dẫn không hợp lệ")
	}
	for _, v := range strings.Split(p, "/") {
		if v == ".." {
			return "", errors.New("Không được đi ra ngoài thẻ nhớ")
		}
	}
	return path.Clean("/" + p), nil
}
func (s *Server) openDir(p string) (*os.File, error) {
	p, e := cleanPath(p)
	if e != nil {
		return nil, e
	}
	fd, e := syscall.Openat(int(s.rootFD.Fd()), ".", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if e != nil {
		return nil, e
	}
	if p != "/" {
		for _, n := range strings.Split(strings.TrimPrefix(p, "/"), "/") {
			next, err := syscall.Openat(fd, n, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
			syscall.Close(fd)
			if err != nil {
				return nil, fmt.Errorf("Không mở được thư mục: %w", err)
			}
			fd = next
		}
	}
	return os.NewFile(uintptr(fd), p), nil
}
func (s *Server) openFile(p string, flags int, perm uint32) (*os.File, error) {
	p, e := cleanPath(p)
	if e != nil {
		return nil, e
	}
	d, e := s.openDir(path.Dir(p))
	if e != nil {
		return nil, e
	}
	defer d.Close()
	fd, e := syscall.Openat(int(d.Fd()), path.Base(p), flags|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, perm)
	if e != nil {
		return nil, e
	}
	f := os.NewFile(uintptr(fd), p)
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, errors.New("Chỉ hỗ trợ tệp thường; không theo liên kết")
	}
	return f, nil
}
func anchored(d *os.File, n string) string { return fmt.Sprintf("/proc/self/fd/%d/%s", d.Fd(), n) }

// ownFolders are the only locked places: this app's private store (trash,
// backups, staging) and the running app itself. Everything else on the card,
// including ROM folders such as .system, belongs to the user.
func (s *Server) ownFolders() []string { return []string{"/.nxtfile", s.appPath} }
func (s *Server) protected(p string) bool {
	p, _ = cleanPath(p)
	p = strings.ToLower(p)
	if p == "/" {
		return true
	}
	for _, r := range s.ownFolders() {
		r = strings.ToLower(r)
		if r == "" {
			continue
		}
		if p == r || strings.HasPrefix(p, r+"/") || strings.HasPrefix(r, p+"/") {
			return true
		}
	}
	return false
}
func (s *Server) writable(p string) error {
	if s.protected(p) {
		return errors.New("Thư mục của NXT Retro File đang được khóa")
	}
	d := s.disk()
	if d.ReadOnly {
		return errors.New("Thẻ nhớ đang ở chế độ chỉ đọc")
	}
	return nil
}
func kind(n string, dir bool) string {
	if dir {
		return "folder"
	}
	switch strings.ToLower(path.Ext(n)) {
	case ".flac", ".mp3", ".m4a", ".aac", ".ogg", ".wav", ".opus", ".ape":
		return "audio"
	case ".mp4", ".mkv", ".avi", ".mov", ".webm", ".ts":
		return "video"
	case ".epub", ".pub", ".pdf", ".mobi", ".cbz", ".cbr", ".azw3":
		return "book"
	case ".rar":
		return "rar"
	case ".zip":
		return "zip"
	case ".sav", ".srm", ".state", ".rtc":
		return "save"
	case ".gba", ".gb", ".gbc", ".sfc", ".nes", ".smc", ".n64", ".z64", ".nds", ".iso", ".chd", ".cue", ".pce", ".md":
		return "game"
	}
	return "file"
}
func (s *Server) listEntries(p string, o ListOptions) (map[string]any, error) {
	order, offset, limit := o.Order, o.Offset, o.Limit
	p, e := cleanPath(p)
	if e != nil {
		return nil, e
	}
	if key := strings.ToLower(p); key == "/.nxtfile" || strings.HasPrefix(key, "/.nxtfile/") {
		return nil, errors.New("Thư mục riêng được bảo vệ")
	}
	d, e := s.openDir(p)
	if e != nil {
		return nil, e
	}
	defer d.Close()
	all, e := d.ReadDir(-1)
	if e != nil {
		return nil, e
	}
	es := make([]Entry, 0, len(all))
	var bytes int64
	concealed := 0
	for _, de := range all {
		if !o.Hidden && strings.HasPrefix(de.Name(), ".") {
			concealed++
			continue
		}
		info, e := os.Lstat(anchored(d, de.Name()))
		if e != nil {
			continue
		}
		locked := s.forbiddenRead(path.Join(p, de.Name()))
		if o.Folders && (!info.IsDir() || locked) {
			continue
		}
		k := kind(de.Name(), info.IsDir())
		if info.Mode()&os.ModeSymlink != 0 {
			k = "link"
		}
		if !info.IsDir() && !info.Mode().IsRegular() && k != "link" {
			continue
		}
		size := info.Size()
		if info.IsDir() {
			size = 0
		}
		es = append(es, Entry{de.Name(), path.Join(p, de.Name()), k, size, info.ModTime().Unix(), locked})
		bytes += size
	}
	sort.Slice(es, func(i, j int) bool {
		a, b := es[i], es[j]
		if (a.Kind == "folder") != (b.Kind == "folder") {
			return a.Kind == "folder"
		}
		if order == "size" && a.Size != b.Size {
			return a.Size > b.Size
		}
		if order == "type" && a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	if offset < 0 {
		offset = 0
	}
	if offset > len(es) {
		offset = len(es)
	}
	if limit < 1 || limit > 128 {
		limit = 128
	}
	end := offset + limit
	if end > len(es) {
		end = len(es)
	}
	return map[string]any{"path": p, "entries": es[offset:end], "total": len(es), "offset": offset, "bytes": bytes, "hidden": concealed}, nil
}
func (s *Server) disk() Disk {
	var st syscall.Statfs_t
	if syscall.Fstatfs(int(s.rootFD.Fd()), &st) != nil {
		return Disk{ReadOnly: true}
	}
	free := st.Bavail * uint64(st.Bsize)
	s.mu.Lock()
	reserved := uint64(0)
	for _, u := range s.uploads {
		if u.ParentID == "" && u.State == "accepted" && u.Size > u.Offset {
			reserved += uint64(u.Size - u.Offset)
		}
	}
	for _, t := range s.tasks {
		if t.State == "running" || t.State == "paused" {
			if t.Reserved > 0 {
				reserved += uint64(t.Reserved)
			}
		}
	}
	s.mu.Unlock()
	avail := uint64(0)
	if free > reserved {
		avail = free - reserved
	}
	return Disk{st.Blocks * uint64(st.Bsize), free, avail, st.Flags&1 != 0}
}
func renameNoReplace(oldDir *os.File, oldName string, newDir *os.File, newName string) error {
	a, e := syscall.BytePtrFromString(oldName)
	if e != nil {
		return e
	}
	b, e := syscall.BytePtrFromString(newName)
	if e != nil {
		return e
	}
	_, _, errno := syscall.Syscall6(sysRenameat2, oldDir.Fd(), uintptr(unsafe.Pointer(a)), newDir.Fd(), uintptr(unsafe.Pointer(b)), 1, 0)
	if errno == syscall.ENOSYS || errno == syscall.EOPNOTSUPP || errno == syscall.EINVAL {
		return reserveAndRename(oldDir, oldName, newDir, newName)
	}
	if errno != 0 {
		return errno
	}
	return nil
}
func (s *Server) unique(p, n string) (string, error) {
	if e := validName(n); e != nil {
		return "", e
	}
	d, e := s.openDir(p)
	if e != nil {
		return "", e
	}
	defer d.Close()
	ext := path.Ext(n)
	base := strings.TrimSuffix(n, ext)
	if base == "" { // ".profile" is a whole name, not an extension.
		base, ext = n, ""
	}
	candidate := n
	for i := 2; i < 10000; i++ {
		_, e := os.Lstat(anchored(d, candidate))
		if errors.Is(e, os.ErrNotExist) {
			return candidate, nil
		}
		if e != nil {
			return "", e
		}
		suffix := fmt.Sprintf(" (%d)%s", i, ext)
		stem := base
		for len(stem)+len(suffix) > 255 && len(stem) > 0 {
			_, w := utf8.DecodeLastRuneInString(stem)
			stem = stem[:len(stem)-w]
		}
		candidate = stem + suffix
	}
	return "", errors.New("Quá nhiều tệp trùng tên")
}
func (s *Server) mkdir(p, n string) error {
	if e := validName(n); e != nil {
		return e
	}
	if e := s.writable(path.Join(p, n)); e != nil {
		return e
	}
	d, e := s.openDir(p)
	if e != nil {
		return e
	}
	defer d.Close()
	return syscall.Mkdirat(int(d.Fd()), n, 0755)
}
func (s *Server) rename(p, n string) error {
	if e := validName(n); e != nil {
		return e
	}
	if e := s.writable(p); e != nil {
		return e
	}
	dst := path.Join(path.Dir(p), n)
	if e := s.writable(dst); e != nil {
		return e
	}
	d, e := s.openDir(path.Dir(p))
	if e != nil {
		return e
	}
	defer d.Close()
	return renameNoReplace(d, path.Base(p), d, n)
}
func atomicJSON(filename string, v any) error {
	b, e := jsonBytes(v)
	if e != nil {
		return e
	}
	temp := filename + ".tmp"
	f, e := os.OpenFile(temp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	if e = os.Rename(temp, filename); e != nil {
		return e
	}
	d, e := os.Open(filepath.Dir(filename))
	if e != nil {
		return e
	}
	defer d.Close()
	e = d.Sync()
	if e == syscall.EINVAL || e == syscall.ENOTSUP {
		return nil
	}
	return e
}
func (s *Server) initPrivate() error {
	for _, p := range []string{".nxtfile", ".nxtfile/staging", ".nxtfile/trash"} {
		parts := strings.Split(p, "/")
		parent := "/"
		if len(parts) > 1 {
			parent = "/" + strings.Join(parts[:len(parts)-1], "/")
		}
		d, e := s.openDir(parent)
		if e != nil {
			return e
		}
		err := syscall.Mkdirat(int(d.Fd()), parts[len(parts)-1], 0700)
		d.Close()
		if err != nil && err != syscall.EEXIST {
			return err
		}
		dir, e := s.openDir("/" + p)
		if e != nil {
			return e
		}
		dir.Close()
	}
	return nil
}
func (s *Server) removeTree(p string) error {
	d, e := s.openDir(path.Dir(p))
	if e != nil {
		return e
	}
	defer d.Close()
	info, e := os.Lstat(anchored(d, path.Base(p)))
	if e != nil {
		return e
	}
	if !info.IsDir() {
		return syscall.Unlinkat(int(d.Fd()), path.Base(p))
	}
	sub, e := s.openDir(p)
	if e != nil {
		return e
	}
	es, e := sub.ReadDir(-1)
	sub.Close()
	if e != nil {
		return e
	}
	for _, de := range es {
		if e = s.removeTree(path.Join(p, de.Name())); e != nil {
			return e
		}
	}
	return os.Remove(anchored(d, path.Base(p)))
}
func (s *Server) copyTree(src, dst string, t *Task) error {
	if e := s.checkTask(t); e != nil {
		return e
	}
	parent, e := s.openDir(path.Dir(src))
	if e != nil {
		return e
	}
	info, e := os.Lstat(anchored(parent, path.Base(src)))
	parent.Close()
	if e != nil {
		return e
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("Không sao chép liên kết tượng trưng")
	}
	if info.IsDir() {
		if e = s.mkdirInternal(dst); e != nil {
			return e
		}
		d, e := s.openDir(src)
		if e != nil {
			return e
		}
		es, e := d.ReadDir(-1)
		d.Close()
		if e != nil {
			return e
		}
		for _, de := range es {
			if e = s.copyTree(path.Join(src, de.Name()), path.Join(dst, de.Name()), t); e != nil {
				return e
			}
		}
		return nil
	}
	in, e := s.openFile(src, syscall.O_RDONLY, 0)
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := s.openFile(dst, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL, uint32(info.Mode().Perm()))
	if e != nil {
		return e
	}
	ok := false
	defer func() {
		out.Close()
		if !ok {
			s.removeTree(dst)
		}
	}()
	buf := make([]byte, 1024*1024)
	for {
		if e = s.checkTask(t); e != nil {
			return e
		}
		n, re := in.Read(buf)
		if n > 0 {
			if _, e = out.Write(buf[:n]); e != nil {
				return e
			}
			s.addBytes(t, int64(n))
		}
		if re == io.EOF {
			break
		}
		if re != nil {
			return re
		}
	}
	if e = out.Sync(); e != nil {
		return e
	}
	ok = true
	return nil
}
func (s *Server) mkdirInternal(p string) error {
	d, e := s.openDir(path.Dir(p))
	if e != nil {
		return e
	}
	defer d.Close()
	return syscall.Mkdirat(int(d.Fd()), path.Base(p), 0755)
}
func (s *Server) sizeTree(p string, count *int) (int64, error) {
	*count++
	if *count > 100000 {
		return 0, errors.New("Thư mục vượt giới hạn 100.000 mục của v1.0")
	}
	d, e := s.openDir(path.Dir(p))
	if e != nil {
		return 0, e
	}
	info, e := os.Lstat(anchored(d, path.Base(p)))
	d.Close()
	if e != nil {
		return 0, e
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return 0, errors.New("Thư mục chứa liên kết tượng trưng")
	}
	if info.Mode().IsRegular() {
		return info.Size(), nil
	}
	if !info.IsDir() {
		return 0, errors.New("Không hỗ trợ tệp đặc biệt")
	}
	sub, e := s.openDir(p)
	if e != nil {
		return 0, e
	}
	es, e := sub.ReadDir(-1)
	sub.Close()
	if e != nil {
		return 0, e
	}
	var n int64
	for _, de := range es {
		v, e := s.sizeTree(path.Join(p, de.Name()), count)
		if e != nil {
			return 0, e
		}
		n += v
	}
	return n, nil
}
func makeServerRoot(root string) (string, *os.File, error) {
	root, e := filepath.Abs(root)
	if e != nil {
		return "", nil, e
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return "", nil, e
	}
	fd, e := syscall.Open(root, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if e != nil {
		return "", nil, e
	}
	return root, os.NewFile(uintptr(fd), root), nil
}

// Legacy FAT drivers can lack RENAME_NOREPLACE. Reserve an empty target with
// O_EXCL/mkdir under the application filesystem mutex before replacing it.
// Existing destinations are never opened for writing by this fallback.
func reserveAndRename(oldDir *os.File, oldName string, newDir *os.File, newName string) error {
	old, e := os.Lstat(anchored(oldDir, oldName))
	if e != nil {
		return e
	}
	var reserved *os.File
	if old.IsDir() {
		if e = syscall.Mkdirat(int(newDir.Fd()), newName, 0700); e != nil {
			return e
		}
		fd, err := syscall.Openat(int(newDir.Fd()), newName, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		reserved = os.NewFile(uintptr(fd), newName)
	} else {
		fd, err := syscall.Openat(int(newDir.Fd()), newName, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0600)
		if err != nil {
			return err
		}
		reserved = os.NewFile(uintptr(fd), newName)
	}
	info, e := reserved.Stat()
	reserved.Close()
	if e != nil {
		return e
	}
	current, e := os.Lstat(anchored(newDir, newName))
	if e != nil || !os.SameFile(info, current) {
		return errors.New("Đích thay đổi trong lúc giữ chỗ")
	}
	e = syscall.Renameat(int(oldDir.Fd()), oldName, int(newDir.Fd()), newName)
	if e != nil {
		current, err := os.Lstat(anchored(newDir, newName))
		if err == nil && os.SameFile(info, current) {
			os.Remove(anchored(newDir, newName))
		}
	}
	return e
}
