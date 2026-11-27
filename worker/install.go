// SPDX-License-Identifier: MIT
package main

import (
	"archive/zip"
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

type AppTarget struct {
	Name      string            `json:"name"`
	Version   string            `json:"version"`
	Previous  string            `json:"previous"`
	Path      string            `json:"path"`
	Prefix    string            `json:"-"`
	Files     int               `json:"files"`
	Bytes     int64             `json:"bytes"`
	DataBytes int64             `json:"data_bytes"`
	Existing  bool              `json:"existing"`
	HasHashes bool              `json:"has_hashes"`
	Generic   bool              `json:"generic"`
	Hashes    map[string]string `json:"-"`
	Preserve  []string          `json:"preserve"`
}
type InstallPlan struct {
	ID           string      `json:"id"`
	ZIP          string      `json:"zip"`
	Size         int64       `json:"size"`
	Modified     int64       `json:"-"`
	Required     int64       `json:"required"`
	Targets      []AppTarget `json:"targets"`
	Warnings     []string    `json:"warnings"`
	NeedsConfirm bool        `json:"needs_rom_confirm"`
}
type AppBackup struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Current  string `json:"current"`
	Path     string `json:"path"`
	Created  int64  `json:"created"`
	Restored bool   `json:"restored"`
}
type InstallStep struct {
	Target    string `json:"target"`
	Stage     string `json:"stage"`
	Backup    string `json:"backup"`
	HadOld    bool   `json:"had_old"`
	Committed bool   `json:"committed"`
}
type InstallTxn struct {
	ID    string        `json:"id"`
	Steps []InstallStep `json:"steps"`
}

var preserveDirs = []string{"data", "profiles", "playlists", "config", "settings", "addons"}

func smallZip(z *zip.File, limit int64) ([]byte, error) {
	if z.UncompressedSize64 > uint64(limit) {
		return nil, errors.New("Metadata trong ZIP quá lớn")
	}
	r, e := z.Open()
	if e != nil {
		return nil, e
	}
	defer r.Close()
	b, e := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("Metadata trong ZIP vượt giới hạn")
	}
	return b, e
}
func (s *Server) exists(p string) bool {
	d, e := s.openDir(path.Dir(p))
	if e != nil {
		return false
	}
	defer d.Close()
	_, e = os.Lstat(anchored(d, path.Base(p)))
	return e == nil
}
func (s *Server) appVersion(p string) string {
	f, e := s.openFile(path.Join(p, "pak.json"), syscall.O_RDONLY, 0)
	if e != nil {
		return "Không rõ"
	}
	defer f.Close()
	var v struct {
		Version string `json:"version"`
	}
	if json.NewDecoder(io.LimitReader(f, 65536)).Decode(&v) != nil {
		return "Không rõ"
	}
	if v.Version == "" {
		return "Không rõ"
	}
	return v.Version
}
func (s *Server) inspectInstall(p string) (*InstallPlan, error) {
	p, e := cleanPath(p)
	if e != nil || s.forbiddenRead(p) {
		return nil, errors.New("ZIP không hợp lệ hoặc nằm trong vị trí được bảo vệ")
	}
	f, e := s.openFile(p, syscall.O_RDONLY, 0)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, e
	}
	zr, e := zip.NewReader(f, st.Size())
	if e != nil {
		return nil, errors.New("Không đọc được ZIP")
	}
	if len(zr.File) > 20000 {
		return nil, errors.New("Gói vượt giới hạn 20.000 mục")
	}
	files := map[string]*zip.File{}
	folded := map[string]bool{}
	prefixes := map[string]string{}
	plan := &InstallPlan{ID: randomID(), ZIP: p, Size: st.Size(), Modified: st.ModTime().UnixNano(), Warnings: []string{}}
	for _, z := range zr.File {
		if !safeZipName(z.Name) || z.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("ZIP có đường dẫn hoặc liên kết không an toàn")
		}
		name := strings.TrimSuffix(z.Name, "/")
		key := strings.ToLower(name)
		if folded[key] && !z.FileInfo().IsDir() {
			return nil, errors.New("ZIP có tên trùng trên thẻ FAT/exFAT")
		}
		folded[key] = true
		if z.FileInfo().IsDir() {
			continue
		}
		if path.Base(name) == ".nxt-install-id" {
			continue
		}
		files[name] = z
		parts := strings.Split(name, "/")
		if prefix, target := s.appPrefix(parts); prefix != "" {
			prefixes[prefix] = target
		}

	}
	if len(prefixes) == 0 && files[s.rom.Entry] != nil && files["pak.json"] != nil {
		b, e := smallZip(files["pak.json"], 65536)
		if e != nil {
			return nil, e
		}
		var v struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(b, &v) != nil || validName(v.Name) != nil {
			return nil, errors.New("Không nhận diện được tên ứng dụng")
		}
		prefixes[""] = s.appTarget(v.Name)
		plan.NeedsConfirm = true
	}
	if len(prefixes) == 0 {
		return nil, fmt.Errorf("Không có gói ứng dụng đúng cấu trúc %s trên %s; ZIP nguồn hoặc bản vá ROM không được cài", s.rom.Apps, s.rom.Name)
	}
	if len(prefixes) > 8 {
		return nil, errors.New("Mỗi ZIP hỗ trợ tối đa 8 ứng dụng")
	}
	keys := []string{}
	for k := range prefixes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, prefix := range keys {
		target := prefixes[prefix]
		if !s.validAppTarget(target) {
			return nil, errors.New("Tên gói .pak không hợp lệ")
		}
		if e = s.writable(target); e != nil {
			return nil, errors.New("Không cập nhật chính NXT Retro File khi đang chạy. Hãy chép bản cập nhật ngoài app.")
		}
		if files[prefix+s.rom.Entry] == nil {
			return nil, fmt.Errorf("%s thiếu %s", path.Base(target), s.rom.Entry)
		}
		if s.rom.Key == "stock" && files[prefix+"config.json"] == nil {
			return nil, errors.New("Gói Stock thiếu config.json để hiện trong Apps")
		}
		a := AppTarget{Name: strings.TrimSuffix(path.Base(target), ".pak"), Version: "Không rõ", Path: target, Prefix: prefix, Hashes: map[string]string{}, Preserve: []string{}, Generic: true}

		for _, metadata := range []string{"pak.json", "build-info.json", "nxt-package.json"} {
			z := files[prefix+metadata]
			if z == nil {
				continue
			}
			b, e := smallZip(z, 65536)
			if e != nil {
				return nil, e
			}
			var m map[string]json.RawMessage
			if json.Unmarshal(b, &m) != nil {
				return nil, fmt.Errorf("%s không phải JSON hợp lệ", metadata)
			}
			for _, field := range []string{"rom", "target_rom", "target"} {
				var rom string
				json.Unmarshal(m[field], &rom)
				if rom != "" && s.compatibleROM(rom) {
					a.Generic = false
				}
				if rom != "" && !s.compatibleROM(rom) && (field != "target" || strings.Contains(strings.ToLower(rom), "stock") || strings.Contains(strings.ToLower(rom), "nextui") || strings.Contains(strings.ToLower(rom), "muos") || strings.Contains(strings.ToLower(rom), "knulli")) {
					return nil, fmt.Errorf("Gói %s dành cho %s; máy đang dùng %s", a.Name, rom, s.rom.Name)
				}
			}
			if metadata == "pak.json" || metadata == "nxt-package.json" {
				var v string
				if json.Unmarshal(m["version"], &v) == nil && len(v) < 128 && v != "" {
					a.Version = v
				}
			}
			if metadata == "nxt-package.json" {
				var expected map[string]string
				if json.Unmarshal(m["files"], &expected) == nil {
					for rel, h := range expected {
						if !safeZipName(rel) || len(h) != 64 {
							return nil, errors.New("Manifest checksum không hợp lệ")
						}
						if _, e = hex.DecodeString(h); e != nil {
							return nil, e
						}
						a.Hashes[rel] = strings.ToLower(h)
					}
				}
			}
		}
		if z := files[prefix+"checksums.sha256"]; z != nil {
			b, e := smallZip(z, 2*1024*1024)
			if e != nil {
				return nil, e
			}
			sc := bufio.NewScanner(strings.NewReader(string(b)))
			sc.Buffer(make([]byte, 4096), 65536)
			for sc.Scan() {
				row := strings.TrimSpace(sc.Text())
				if row == "" {
					continue
				}
				if len(row) < 67 || row[64] != ' ' {
					return nil, errors.New("Danh sách checksum không hợp lệ")
				}
				h := row[:64]
				rel := strings.TrimPrefix(strings.TrimSpace(row[65:]), "*")
				if _, e = hex.DecodeString(h); e != nil || !safeZipName(rel) {
					return nil, errors.New("Đường dẫn checksum không hợp lệ")
				}
				a.Hashes[rel] = strings.ToLower(h)
			}
			if e = sc.Err(); e != nil {
				return nil, e
			}
		}
		for name, z := range files {
			if strings.HasPrefix(name, prefix) {
				rel := strings.TrimPrefix(name, prefix)
				if strings.Contains(rel, "/") && strings.HasSuffix(strings.Split(rel, "/")[0], ".pak") {
					return nil, errors.New("Gói .pak lồng nhau không được hỗ trợ")
				}
				a.Files++
				if z.UncompressedSize64 > 1<<40 || a.Bytes > 1<<40-int64(z.UncompressedSize64) {
					return nil, errors.New("Gói quá lớn")
				}
				a.Bytes += int64(z.UncompressedSize64)
			}
		}
		for rel := range a.Hashes {
			if files[prefix+rel] == nil {
				return nil, fmt.Errorf("Thiếu tệp theo manifest: %s", rel)
			}
		}
		a.HasHashes = len(a.Hashes) > 0
		plan.NeedsConfirm = plan.NeedsConfirm || a.Generic
		a.Existing = s.exists(target)
		if a.Existing {
			a.Previous = s.appVersion(target)
			for _, dir := range preserveDirs {
				src := path.Join(target, dir)
				if !s.exists(src) {
					continue
				}
				count := 0
				n, e := s.sizeTree(src, &count)
				if e != nil {
					return nil, fmt.Errorf("Không giữ được dữ liệu %s: %w", dir, e)
				}
				a.Preserve = append(a.Preserve, dir)
				a.DataBytes += n
			}
		}
		plan.Required += a.Bytes + a.DataBytes
		plan.Targets = append(plan.Targets, a)
	}
	for name := range files {
		inside := false
		for _, a := range plan.Targets {
			if strings.HasPrefix(name, a.Prefix) {
				inside = true
				break
			}
		}
		if !inside {
			low := strings.ToLower(name)
			base := strings.ToLower(path.Base(name))
			if !(strings.HasSuffix(low, ".md") || strings.HasPrefix(base, "readme") || strings.HasPrefix(base, "cai_dat") || strings.HasPrefix(base, "huong_dan") || strings.Contains(low, "license") || base == "validation.json" || base == "build-info.json") {
				return nil, fmt.Errorf("ZIP có tệp ngoài gói ứng dụng (%s). V0.2 không cài bản vá ROM hay thư viện hệ thống.", name)
			}
		}
	}
	if plan.NeedsConfirm {
		plan.Warnings = append(plan.Warnings, "Gói không ghi rõ ROM: cần xác nhận dành cho "+s.rom.Name+".")
	}
	plan.Warnings = append(plan.Warnings, "Đóng ứng dụng cần cập nhật. Gói cũ được sao lưu nguyên thư mục; giữ các thư mục dữ liệu phổ biến.")
	return plan, nil
}
func (s *Server) installRoutes(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Path {
	case "/native/zip/inspect":
		if r.Method != "POST" {
			return false
		}
		var v struct {
			Path string `json:"path"`
		}
		if !decode(w, r, &v) {
			return true
		}
		p, e := s.inspectInstall(v.Path)
		if e != nil {
			fail(w, e)
			return true
		}
		s.mu.Lock()
		if s.plans == nil || len(s.plans) > 8 {
			s.plans = map[string]*InstallPlan{}
		}
		s.plans[p.ID] = p
		s.mu.Unlock()
		reply(w, p)
		return true
	case "/native/zip/install":
		if r.Method != "POST" {
			return false
		}
		var v struct {
			ID         string `json:"id"`
			ConfirmROM bool   `json:"confirm_rom"`
		}
		if !decode(w, r, &v) {
			return true
		}
		s.mu.Lock()
		p := s.plans[v.ID]
		s.mu.Unlock()
		if p == nil {
			fail(w, errors.New("Hãy đọc lại ZIP trước khi cài"))
			return true
		}
		if p.NeedsConfirm && !v.ConfirmROM {
			fail(w, fmt.Errorf("Cần xác nhận gói dành cho %s", s.rom.Name))
			return true
		}
		d := s.disk()
		if d.ReadOnly || uint64(p.Required) > d.Available {
			fail(w, errors.New("Không đủ chỗ trống để cài và giữ dữ liệu"))
			return true
		}
		t := &Task{ID: randomID(), Name: "Cài " + p.Targets[0].Name, Detail: fmt.Sprintf("%d ứng dụng · Sao lưu trước khi cài", len(p.Targets)), State: "queued", Op: "install", Install: p}
		if e := s.enqueue(t); e != nil {
			fail(w, e)
			return true
		}
		s.mu.Lock()
		delete(s.plans, v.ID)
		s.mu.Unlock()
		reply(w, map[string]string{"id": t.ID})
		return true
	case "/native/backups":
		if r.Method != "GET" {
			return false
		}
		s.mu.Lock()
		out := append([]AppBackup{}, s.backups...)
		s.mu.Unlock()
		reply(w, out)
		return true
	case "/native/rollback":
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
		var b *AppBackup
		for _, x := range s.backups {
			if x.ID == v.ID && !x.Restored {
				copy := x
				b = &copy
				break
			}
		}
		s.mu.Unlock()
		if b == nil {
			fail(w, errors.New("Không có bản sao lưu hợp lệ"))
			return true
		}
		t := &Task{ID: randomID(), Name: "Khôi phục " + b.Name, Detail: b.Path, State: "queued", Op: "rollback", Restore: b}
		if e := s.enqueue(t); e != nil {
			fail(w, e)
			return true
		}
		reply(w, map[string]string{"id": t.ID})
		return true
	}
	return false
}
func (s *Server) ensureDirs(p string) error {
	p, e := cleanPath(p)
	if e != nil {
		return e
	}
	parts := strings.Split(strings.TrimPrefix(p, "/"), "/")
	cur := "/"
	for _, n := range parts {
		if n == "" {
			continue
		}
		cur = path.Join(cur, n)
		e = s.mkdirInternal(cur)
		if e != nil && e != syscall.EEXIST {
			return e
		}
		d, e := s.openDir(cur)
		if e != nil {
			return e
		}
		d.Close()
	}
	return nil
}
func (s *Server) moveInternal(a, b string) error {
	ad, e := s.openDir(path.Dir(a))
	if e != nil {
		return e
	}
	defer ad.Close()
	bd, e := s.openDir(path.Dir(b))
	if e != nil {
		return e
	}
	defer bd.Close()
	if e = renameNoReplace(ad, path.Base(a), bd, path.Base(b)); e != nil {
		return e
	}
	for _, d := range []*os.File{ad, bd} {
		if e = d.Sync(); e != nil && e != syscall.EINVAL && e != syscall.ENOTSUP {
			return e
		}
	}
	return nil
}
func (s *Server) appRunning(target string) bool {
	prefix := filepath.Join(s.root, filepath.FromSlash(strings.TrimPrefix(target, "/"))) + string(os.PathSeparator)
	es, _ := os.ReadDir("/proc")
	for _, e := range es {
		if !e.IsDir() {
			continue
		}
		exe, err := os.Readlink("/proc/" + e.Name() + "/exe")
		if err == nil && strings.HasPrefix(exe, prefix) {
			return true
		}
		cmd, _ := os.ReadFile("/proc/" + e.Name() + "/cmdline")
		for _, arg := range strings.Split(string(cmd), "\x00") {
			if strings.HasPrefix(arg, prefix) {
				return true
			}
		}
	}
	return false
}
func (s *Server) copyZipFile(z *zip.File, dest, expected string, t *Task) error {
	if e := s.checkTask(t); e != nil {
		return e
	}
	if e := s.ensureDirs(path.Dir(dest)); e != nil {
		return e
	}
	in, e := z.Open()
	if e != nil {
		return e
	}
	defer in.Close()
	peek := bufio.NewReader(in)
	head, _ := peek.Peek(20)
	mode := uint32(0644)
	if strings.HasSuffix(dest, ".sh") || path.Base(dest) == "launch.sh" {
		mode = 0755
	}
	if len(head) >= 20 && string(head[:4]) == "\x7fELF" {
		if head[4] != 2 || head[5] != 1 || int(head[18])|int(head[19])<<8 != 183 {
			return errors.New("Gói có chương trình không phải ARM64 của Brick Pro")
		}
		mode = 0755
	}
	out, e := s.openFile(dest, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL, mode)
	if e != nil {
		return e
	}
	defer out.Close()
	h := sha256.New()
	buf := make([]byte, 256*1024)
	var n int64
	for {
		if e = s.checkTask(t); e != nil {
			return e
		}
		k, re := peek.Read(buf)
		if k > 0 {
			n += int64(k)
			if uint64(n) > z.UncompressedSize64 {
				return errors.New("ZIP sai kích thước")
			}
			if _, e = out.Write(buf[:k]); e != nil {
				return e
			}
			if expected != "" {
				h.Write(buf[:k])
			}
			s.addBytes(t, int64(k))
		}
		if re == io.EOF {
			break
		}
		if re != nil {
			return re
		}
	}
	if uint64(n) != z.UncompressedSize64 {
		return errors.New("ZIP thiếu dữ liệu")
	}
	if expected != "" && hex.EncodeToString(h.Sum(nil)) != expected {
		return fmt.Errorf("Checksum không khớp: %s", z.Name)
	}
	return out.Sync()
}
func (s *Server) preserveData(src, dst, rel string, hashes map[string]string, t *Task) error {
	d, e := s.openDir(path.Dir(src))
	if e != nil {
		return e
	}
	st, e := os.Lstat(anchored(d, path.Base(src)))
	d.Close()
	if e != nil {
		return e
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return errors.New("Không giữ dữ liệu qua symlink")
	}
	if st.IsDir() {
		if e = s.ensureDirs(dst); e != nil {
			return e
		}
		dir, e := s.openDir(src)
		if e != nil {
			return e
		}
		es, e := dir.ReadDir(-1)
		dir.Close()
		if e != nil {
			return e
		}
		for _, x := range es {
			if e = s.preserveData(path.Join(src, x.Name()), path.Join(dst, x.Name()), path.Join(rel, x.Name()), hashes, t); e != nil {
				return e
			}
		}
		return nil
	}
	if hashes[rel] != "" {
		return nil
	}
	if s.exists(dst) {
		if e = s.removeTree(dst); e != nil {
			return e
		}
	}
	return s.copyTree(src, dst, t)
}
func (s *Server) saveTxn(tx *InstallTxn) error {
	return atomicJSON(filepath.Join(s.data, "install-transaction.json"), tx)
}
func (s *Server) rollbackTxn(tx *InstallTxn) error {
	for i := len(tx.Steps) - 1; i >= 0; i-- {
		st := tx.Steps[i]
		if s.exists(st.Backup) {
			if s.exists(st.Target) {
				marker, e := s.openFile(path.Join(st.Target, ".nxt-install-id"), syscall.O_RDONLY, 0)
				same := false
				if e == nil {
					b, _ := io.ReadAll(io.LimitReader(marker, 100))
					marker.Close()
					same = string(b) == tx.ID
				}
				if !same {
					return errors.New("Đích thay đổi; giữ bản sao lưu để khôi phục thủ công")
				}
				q := path.Join("/.nxtfile/recovery", tx.ID, fmt.Sprintf("app-%d", i))
				if e = s.ensureDirs(path.Dir(q)); e != nil {
					return e
				}
				if e = s.moveInternal(st.Target, q); e != nil {
					return e
				}
			}
			if e := s.moveInternal(st.Backup, st.Target); e != nil {
				return e
			}
		} else if !st.HadOld && s.exists(st.Target) {
			marker, e := s.openFile(path.Join(st.Target, ".nxt-install-id"), syscall.O_RDONLY, 0)
			if e == nil {
				b, _ := io.ReadAll(io.LimitReader(marker, 100))
				marker.Close()
				if string(b) == tx.ID {
					q := path.Join("/.nxtfile/recovery", tx.ID, fmt.Sprintf("app-%d", i))
					if e = s.ensureDirs(path.Dir(q)); e != nil {
						return e
					}
					if e = s.moveInternal(st.Target, q); e != nil {
						return e
					}
				}
			}
		}
	}
	return nil
}
func (s *Server) installJob(t *Task) (err error) {
	p := t.Install
	if p == nil {
		return errors.New("Thiếu kế hoạch cài")
	}
	s.fsMu.Lock()
	defer s.fsMu.Unlock()
	f, e := s.openFile(p.ZIP, syscall.O_RDONLY, 0)
	if e != nil {
		return e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || st.Size() != p.Size || st.ModTime().UnixNano() != p.Modified {
		return errors.New("ZIP đã thay đổi; hãy đọc lại gói")
	}
	disk := s.disk()
	if disk.ReadOnly || uint64(p.Required) > disk.Available {
		return errors.New("Không đủ dung lượng trước khi cài")
	}
	for _, a := range p.Targets {
		if s.appRunning(a.Path) {
			return fmt.Errorf("%s đang chạy. Hãy đóng ứng dụng trước khi cập nhật", a.Name)
		}
	}
	zr, e := zip.NewReader(f, p.Size)
	if e != nil {
		return e
	}
	stage := path.Join("/.nxtfile/install", t.ID)
	if e = s.ensureDirs(stage); e != nil {
		return e
	}
	tx := &InstallTxn{ID: t.ID}
	committing := false
	ok := false
	defer func() {
		if !ok && committing {
			if re := s.rollbackTxn(tx); re != nil {
				err = fmt.Errorf("%v; khôi phục tự động: %w", err, re)
				return
			}
		}
		s.removeTree(stage)
		os.Remove(filepath.Join(s.data, "install-transaction.json"))
	}()
	s.mu.Lock()
	t.Total = p.Required
	t.Reserved = p.Required
	s.mu.Unlock()
	for i, a := range p.Targets {
		dest := path.Join(stage, fmt.Sprintf("app-%d", i))
		if e = s.ensureDirs(dest); e != nil {
			return e
		}
		for _, z := range zr.File {
			if z.FileInfo().IsDir() || path.Base(z.Name) == ".nxt-install-id" || !strings.HasPrefix(z.Name, a.Prefix) {
				continue
			}
			rel := strings.TrimPrefix(z.Name, a.Prefix)
			if e = s.copyZipFile(z, path.Join(dest, rel), a.Hashes[rel], t); e != nil {
				return e
			}
		}
		for _, dir := range a.Preserve {
			if e = s.preserveData(path.Join(a.Path, dir), path.Join(dest, dir), dir, a.Hashes, t); e != nil {
				return e
			}
		}
		marker, e := s.openFile(path.Join(dest, ".nxt-install-id"), syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL, 0600)
		if e != nil {
			return e
		}
		_, e = marker.WriteString(tx.ID)
		if e == nil {
			e = marker.Sync()
		}
		marker.Close()
		if e != nil {
			return e
		}
		backup := path.Join("/.nxtfile/backups", t.ID, fmt.Sprintf("app-%d", i))
		if e = s.ensureDirs(path.Dir(backup)); e != nil {
			return e
		}
		tx.Steps = append(tx.Steps, InstallStep{Target: a.Path, Stage: dest, Backup: backup, HadOld: s.exists(a.Path)})
	}
	if e = s.saveTxn(tx); e != nil {
		return e
	}
	committing = true
	for i := range tx.Steps {
		step := &tx.Steps[i]
		if e = s.checkTask(t); e != nil {
			return e
		}
		if e = s.ensureDirs(path.Dir(step.Target)); e != nil {
			return e
		}
		if step.HadOld {
			if e = s.moveInternal(step.Target, step.Backup); e != nil {
				return e
			}
		}
		if e = s.moveInternal(step.Stage, step.Target); e != nil {
			return e
		}
		step.Committed = true
		if e = s.saveTxn(tx); e != nil {
			return e
		}
	}
	adds := []backupRecord{}
	for i, step := range tx.Steps {
		if step.HadOld {
			a := p.Targets[i]
			adds = append(adds, backupRecord{AppBackup{ID: randomID(), Name: a.Name, Version: a.Previous, Current: a.Version, Path: a.Path, Created: time.Now().Unix()}, step.Backup})
		}
	}
	if e = s.commitBackupIndex(tx.ID, adds, ""); e != nil {
		return e
	}
	ok = true
	return nil
}

type backupRecord struct {
	AppBackup
	Payload string `json:"payload"`
}
type backupStore struct {
	LastTransaction string         `json:"last_transaction"`
	Backups         []backupRecord `json:"backups"`
}

func (s *Server) saveBackupsLocked() error {
	v := backupStore{LastTransaction: s.lastInstallTransaction, Backups: []backupRecord{}}
	for _, b := range s.backups {
		v.Backups = append(v.Backups, backupRecord{b, s.backupLocations[b.ID]})
	}
	return atomicJSON(filepath.Join(s.data, "app-backups.json"), v)
}
func validPrivatePath(p, prefix string) bool {
	clean, e := cleanPath(p)
	return e == nil && clean == p && strings.HasPrefix(p, prefix+"/")
}
func (s *Server) loadInstaller() error {
	s.plans = map[string]*InstallPlan{}
	s.backupLocations = map[string]string{}
	b, e := os.ReadFile(filepath.Join(s.data, "app-backups.json"))
	if e == nil {
		var v backupStore
		if json.Unmarshal(b, &v) != nil {
			return errors.New("Metadata sao lưu không hợp lệ")
		}
		s.lastInstallTransaction = v.LastTransaction
		for _, x := range v.Backups {
			if !validID(x.ID) || !validPrivatePath(x.Payload, "/.nxtfile/backups") || !s.validAppTarget(x.Path) || s.protected(x.Path) {
				continue
			}
			s.backups = append(s.backups, x.AppBackup)
			s.backupLocations[x.ID] = x.Payload
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	b, e = os.ReadFile(filepath.Join(s.data, "install-transaction.json"))
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	var tx InstallTxn
	if json.Unmarshal(b, &tx) != nil || !validID(tx.ID) {
		return errors.New("Giao dịch cài đặt cần kiểm tra thủ công")
	}
	for _, st := range tx.Steps {
		if !s.validAppTarget(st.Target) || s.protected(st.Target) || !validPrivatePath(st.Backup, "/.nxtfile/backups/"+tx.ID) || !validPrivatePath(st.Stage, "/.nxtfile/install/"+tx.ID) {
			return errors.New("Giao dịch cài đặt không hợp lệ")
		}
	}
	if s.lastInstallTransaction != tx.ID {
		if e = s.rollbackTxn(&tx); e != nil {
			return e
		}
	}
	s.removeTree(path.Join("/.nxtfile/install", tx.ID))
	return os.Remove(filepath.Join(s.data, "install-transaction.json"))
}

// Save the index atomically as the commit record. In-memory state is restored if
// persistence fails; the journal can then restore every original application.
func (s *Server) commitBackupIndex(txID string, add []backupRecord, restoredID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := append([]AppBackup{}, s.backups...)
	oldTx := s.lastInstallTransaction
	for i := range s.backups {
		if s.backups[i].ID == restoredID {
			s.backups[i].Restored = true
		}
	}
	for _, a := range add {
		s.backups = append([]AppBackup{a.AppBackup}, s.backups...)
		s.backupLocations[a.ID] = a.Payload
	}
	s.lastInstallTransaction = txID
	if e := s.saveBackupsLocked(); e != nil {
		s.backups = old
		s.lastInstallTransaction = oldTx
		for _, a := range add {
			delete(s.backupLocations, a.ID)
		}
		return e
	}
	return nil
}
func (s *Server) rollbackJob(t *Task) (err error) {
	b := t.Restore
	if b == nil {
		return errors.New("Thiếu bản sao lưu")
	}
	s.fsMu.Lock()
	defer s.fsMu.Unlock()
	if s.appRunning(b.Path) {
		return errors.New("Ứng dụng đang chạy; đóng trước khi khôi phục")
	}
	s.mu.Lock()
	old := s.backupLocations[b.ID]
	used := false
	for _, x := range s.backups {
		if x.ID == b.ID {
			used = x.Restored
		}
	}
	s.mu.Unlock()
	if used || !validPrivatePath(old, "/.nxtfile/backups") || !s.exists(old) {
		return errors.New("Dữ liệu sao lưu không còn")
	}
	count := 0
	size, e := s.sizeTree(old, &count)
	if e != nil {
		return e
	}
	disk := s.disk()
	if disk.ReadOnly || uint64(size) > disk.Available {
		return errors.New("Không đủ chỗ để khôi phục an toàn")
	}
	s.mu.Lock()
	t.Total = size
	t.Reserved = size
	s.mu.Unlock()
	stage := path.Join("/.nxtfile/install", t.ID, "app-0")
	if e = s.ensureDirs(path.Dir(stage)); e != nil {
		return e
	}
	if e = s.copyTree(old, stage, t); e != nil {
		s.removeTree(path.Dir(stage))
		return e
	}
	s.removeTree(path.Join(stage, ".nxt-install-id"))
	f, e := s.openFile(path.Join(stage, ".nxt-install-id"), syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = f.WriteString(t.ID)
	if e == nil {
		e = f.Sync()
	}
	f.Close()
	if e != nil {
		return e
	}
	backup := path.Join("/.nxtfile/backups", t.ID, "app-0")
	if e = s.ensureDirs(path.Dir(backup)); e != nil {
		return e
	}
	step := InstallStep{Target: b.Path, Stage: stage, Backup: backup, HadOld: s.exists(b.Path)}
	tx := &InstallTxn{ID: t.ID, Steps: []InstallStep{step}}
	if e = s.saveTxn(tx); e != nil {
		return e
	}
	committed := false
	defer func() {
		if !committed {
			if re := s.rollbackTxn(tx); re != nil {
				err = fmt.Errorf("%v; khôi phục tự động: %w", err, re)
				return
			}
		}
		s.removeTree(path.Dir(stage))
		os.Remove(filepath.Join(s.data, "install-transaction.json"))
	}()
	if step.HadOld {
		if e = s.moveInternal(b.Path, backup); e != nil {
			return e
		}
	}
	if e = s.moveInternal(stage, b.Path); e != nil {
		return e
	}
	adds := []backupRecord{}
	if step.HadOld {
		adds = append(adds, backupRecord{AppBackup{ID: randomID(), Name: b.Name, Version: s.appVersion(backup), Current: b.Version, Path: b.Path, Created: time.Now().Unix()}, backup})
	}
	if e = s.commitBackupIndex(t.ID, adds, b.ID); e != nil {
		return e
	}
	committed = true
	return nil
}
