// SPDX-License-Identifier: MIT
package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

type otaFile struct {
	Name    string `json:"name"`
	SHA256  string `json:"sha256"`
	Mode    uint32 `json:"mode"`
	OldMode uint32 `json:"old_mode"`
	HadOld  bool   `json:"had_old"`
}
type otaPlan struct {
	Version string    `json:"version"`
	ROM     string    `json:"rom"`
	Device  string    `json:"device,omitempty"`
	Files   []otaFile `json:"files"`
	Phase   string    `json:"phase,omitempty"`
}

func requireOTAFree(dir string, n int64) error {
	var fs syscall.Statfs_t
	if e := syscall.Statfs(dir, &fs); e != nil {
		return e
	}
	if n < 0 || uint64(n) > fs.Bavail*uint64(fs.Bsize) {
		return errors.New("Không đủ chỗ trống để tải, kiểm tra và giữ bản sao ứng dụng")
	}
	return nil
}
func validOTARel(n string) bool {
	return safeZipName(n) && !strings.HasSuffix(n, "/") && n != "data" && !strings.HasPrefix(n, "data/") && !strings.HasPrefix(n, ".")
}
func otaTarget(app, rom, name string) (string, error) {
	if name == "@knulli-entry" {
		if rom != "knulli" {
			return "", errors.New("Shortcut không khớp ROM")
		}
		return filepath.Join(filepath.Dir(app), "NXT Retro File.sh"), nil
	}
	if !validOTARel(name) {
		return "", errors.New("Tệp OTA có đường dẫn không hợp lệ")
	}
	return filepath.Join(app, filepath.FromSlash(name)), nil
}
func otaStageFile(app, name string) string {
	return filepath.Join(app, "data", "ota", "stage", filepath.FromSlash(name))
}
func otaBackupFile(app, name string) string {
	return filepath.Join(app, "data", "ota", "backup", filepath.FromSlash(name))
}
func fileSHA(p string) (string, error) {
	f, e := os.Open(p)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.CopyBuffer(h, f, make([]byte, 64*1024))
	return hex.EncodeToString(h.Sum(nil)), e
}
func syncDir(p string) error {
	f, e := os.Open(p)
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
func noLinkParents(root, target string) error {
	rel, e := filepath.Rel(root, filepath.Dir(target))
	if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return errors.New("Đường dẫn ra ngoài thư mục ứng dụng")
	}
	p := root
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if part == "." || part == "" {
			continue
		}
		p = filepath.Join(p, part)
		st, e := os.Lstat(p)
		if os.IsNotExist(e) {
			if e = os.Mkdir(p, 0755); e != nil {
				return e
			}
			continue
		}
		if e != nil {
			return e
		}
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return errors.New("Thư mục cập nhật chứa liên kết hoặc tệp bất thường")
		}
	}
	if st, e := os.Lstat(target); e == nil && (!st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0) {
		return errors.New("Đích cập nhật không phải tệp thường")
	} else if e != nil && !os.IsNotExist(e) {
		return e
	}
	return nil
}
func copyAtomic(source, target string, mode os.FileMode) error {
	in, e := os.Open(source)
	if e != nil {
		return e
	}
	defer in.Close()
	if e = os.MkdirAll(filepath.Dir(target), 0755); e != nil {
		return e
	}
	tmp, e := os.CreateTemp(filepath.Dir(target), ".nxt-ota-tmp-")
	if e != nil {
		return e
	}
	name := tmp.Name()
	defer os.Remove(name)
	_, e = io.CopyBuffer(tmp, in, make([]byte, 64*1024))
	if e == nil {
		e = tmp.Chmod(mode.Perm())
	}
	if e == nil {
		e = tmp.Sync()
	}
	ce := tmp.Close()
	if e == nil {
		e = ce
	}
	if e == nil {
		e = os.Rename(name, target)
	}
	if e == nil {
		e = syncDir(filepath.Dir(target))
	}
	return e
}
func syncTreeDirs(root string) error {
	dirs := []string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		if e := syncDir(dirs[i]); e != nil {
			return e
		}
	}
	return syncDir(filepath.Dir(root))
}
func readOTAPlan(app, name string) (otaPlan, error) {
	var p otaPlan
	b, e := os.ReadFile(filepath.Join(app, "data", "ota", name))
	if e != nil {
		return p, e
	}
	if len(b) > 512*1024 || json.Unmarshal(b, &p) != nil {
		return p, errors.New("Nhật ký OTA không hợp lệ")
	}
	if p.Device != deviceKey() && !(p.Device == "" && deviceKey() == "brickpro") {
		return p, errors.New("Nhật ký OTA dành cho mẫu máy khác")
	}
	if _, ok := romProfile(p.ROM); !ok {
		return p, errors.New("ROM trong nhật ký OTA không hợp lệ")
	}
	if _, _, e = numericVersion(p.Version); e != nil {
		return p, e
	}
	if len(p.Files) == 0 || len(p.Files) > 1024 {
		return p, errors.New("Danh sách tệp OTA không hợp lệ")
	}
	seen := map[string]bool{}
	for _, f := range p.Files {
		if seen[f.Name] || !validDigest("sha256:"+f.SHA256) {
			return p, errors.New("Checksum nhật ký OTA không hợp lệ")
		}
		if _, e = otaTarget(app, p.ROM, f.Name); e != nil {
			return p, e
		}
		seen[f.Name] = true
	}
	return p, nil
}
func (s *Server) prepareOTA(ctx context.Context, zipPath, latest string) error {
	zr, e := zip.OpenReader(zipPath)
	if e != nil {
		return e
	}
	defer zr.Close()
	if len(zr.File) > 1200 {
		return errors.New("Gói OTA quá nhiều mục")
	}
	prefix := s.otaZipPrefix()
	files := map[string]*zip.File{}
	folded := map[string]bool{}
	var total uint64
	for _, z := range zr.File {
		if !safeZipName(z.Name) || z.Mode()&os.ModeSymlink != 0 {
			return errors.New("Gói OTA chứa đường dẫn hoặc liên kết không an toàn")
		}
		if z.FileInfo().IsDir() {
			continue
		}
		name := ""
		switch {
		case strings.HasPrefix(z.Name, prefix):
			name = strings.TrimPrefix(z.Name, prefix)
		case s.rom.Key == "knulli" && z.Name == "roms/ports/NXT Retro File.sh":
			name = "@knulli-entry"
		case z.Name == "CAI_DAT.txt":
			continue
		default:
			return fmt.Errorf("Tệp ngoài gói ROM đang dùng: %s", z.Name)
		}
		if name == "data/README.txt" {
			continue
		}
		if name != "@knulli-entry" && !validOTARel(name) {
			return errors.New("Gói OTA định ghi vào dữ liệu hoặc đường dẫn không hợp lệ")
		}
		key := strings.ToLower(name)
		if folded[key] {
			return errors.New("Gói OTA có tên trùng")
		}
		folded[key] = true
		if z.UncompressedSize64 > 256*1024*1024 || total+z.UncompressedSize64 > 512*1024*1024 {
			return errors.New("Gói OTA quá lớn sau giải nén")
		}
		total += z.UncompressedSize64
		files[name] = z
	}
	for _, name := range []string{"launch.sh", "nxt-file.elf", "nxt-file-worker", "rom.conf", "ota.json", "pak.json", "build-info.json", "checksums.sha256", "assets/sans.ttf", "assets/sans-bold.ttf", "assets/symbols.ttf", "assets/icons.bmp", "lib/libnxt-file-player.so", "lib/libnxt-file-doc.so"} {
		if files[name] == nil {
			return fmt.Errorf("Gói OTA thiếu %s", name)
		}
	}
	if s.rom.Key == "stock" && files["config.json"] == nil {
		return errors.New("Gói Stock thiếu config.json")
	}
	if s.rom.Key == "muos" && files["mux_launch.sh"] == nil {
		return errors.New("Gói muOS thiếu mux_launch.sh")
	}
	if s.rom.Key == "knulli" && files["@knulli-entry"] == nil {
		return errors.New("Gói KNULLI thiếu shortcut Ports")
	}
	config, e := smallZip(files["rom.conf"], 4096)
	if e != nil {
		return e
	}
	expected := fmt.Sprintf("NXT_FILE_ROM='%s'\nNXT_ROM_KEY='%s'\n", s.rom.Name, s.rom.Key)
	if string(config) != expected {
		return errors.New("Cấu hình khởi chạy không khớp ROM hiện tại")
	}
	repoConfig, e := smallZip(files["ota.json"], 4096)
	if e != nil {
		return e
	}
	var repoValue struct {
		Repository string `json:"repository"`
	}
	if json.Unmarshal(repoConfig, &repoValue) != nil || repoValue.Repository != s.otaSnapshot().Repository {
		return errors.New("Gói cập nhật định đổi nguồn GitHub; hãy dùng đúng gói của tác giả")
	}
	meta, e := smallZip(files["build-info.json"], 256*1024)
	if e != nil {
		return e
	}
	var info struct {
		App     string `json:"app"`
		Version string `json:"version"`
		ROM     string `json:"rom"`
		Arch    string `json:"architecture"`
		Device  string `json:"device_key"`
		Canvas  []int  `json:"physical_canvas"`
	}
	if json.Unmarshal(meta, &info) != nil || info.App != "NXT Retro File" || info.Version != latest || !s.compatibleROM(info.ROM) || info.Arch != "aarch64" {
		return errors.New("Gói OTA sai ứng dụng, phiên bản, ROM hoặc kiến trúc")
	}
	if !matchesDevice(info.Device, info.Canvas) {
		return errors.New("Gói OTA dành cho mẫu máy hoặc màn hình khác")
	}
	b, e := smallZip(files["checksums.sha256"], 256*1024)
	if e != nil {
		return e
	}
	hashes := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		parts := strings.SplitN(line, "  ", 2)
		if len(parts) != 2 || !validDigest("sha256:"+parts[0]) || !validOTARel(parts[1]) || hashes[parts[1]] != "" {
			return errors.New("Manifest SHA-256 của gói không hợp lệ")
		}
		hashes[parts[1]] = strings.ToLower(parts[0])
	}
	if e = requireOTAFree(s.otaDir(), int64(total)*2+16*1024*1024); e != nil {
		return e
	}
	stage := filepath.Join(s.otaDir(), "stage")
	if e = os.RemoveAll(stage); e != nil {
		return e
	}
	if e = os.MkdirAll(stage, 0700); e != nil {
		return e
	}
	success := false
	defer func() {
		if !success {
			os.RemoveAll(stage)
		}
	}()
	plan := otaPlan{Version: latest, ROM: s.rom.Key, Device: deviceKey()}
	names := []string{}
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		z := files[n]
		if n != "checksums.sha256" && n != "@knulli-entry" && hashes[n] == "" {
			return fmt.Errorf("Gói thiếu checksum của %s", n)
		}
		dest := filepath.Join(stage, filepath.FromSlash(n))
		if e = os.MkdirAll(filepath.Dir(dest), 0755); e != nil {
			return e
		}
		in, e := z.Open()
		if e != nil {
			return e
		}
		out, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			in.Close()
			return e
		}
		h := sha256.New()
		written, e := io.CopyBuffer(io.MultiWriter(out, h), io.LimitReader(in, int64(z.UncompressedSize64)+1), make([]byte, 64*1024))
		in.Close()
		mode := os.FileMode(0644)
		if strings.HasSuffix(n, ".sh") || n == "nxt-file.elf" || n == "nxt-file-worker" || n == "@knulli-entry" {
			mode = 0755
		}
		if e == nil {
			e = out.Chmod(mode)
		}
		if e == nil {
			e = out.Sync()
		}
		out.Close()
		sum := hex.EncodeToString(h.Sum(nil))
		if e != nil || written != int64(z.UncompressedSize64) {
			return errors.New("Gói OTA hỏng hoặc giải nén không đủ dữ liệu")
		}
		if hashes[n] != "" && sum != hashes[n] {
			return fmt.Errorf("Checksum không khớp: %s", n)
		}
		if n == "nxt-file.elf" || n == "nxt-file-worker" || strings.HasSuffix(n, ".so") {
			f, e := os.Open(dest)
			if e != nil {
				return e
			}
			header := make([]byte, 20)
			_, e = io.ReadFull(f, header)
			f.Close()
			if e != nil || string(header[:4]) != "\x7fELF" || header[4] != 2 || header[5] != 1 || header[18] != 183 || header[19] != 0 {
				return errors.New("Chương trình không phải ARM64 Linux")
			}
		}
		plan.Files = append(plan.Files, otaFile{Name: n, SHA256: sum, Mode: uint32(mode)})
	}
	for n := range hashes {
		if files[n] == nil {
			return fmt.Errorf("Manifest liệt kê tệp không có trong gói: %s", n)
		}
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	if e = copyAtomic(exe, filepath.Join(s.otaDir(), "helper"), 0755); e != nil {
		return e
	}
	if e = syncTreeDirs(stage); e != nil {
		return e
	}
	if e = atomicJSON(filepath.Join(s.otaDir(), "pending.json"), plan); e != nil {
		return e
	}
	if e = syncDir(s.otaDir()); e != nil {
		return e
	}
	success = true
	return nil
}
func (s *Server) armOTAApply() error {
	if !s.otaGate.TryLock() {
		return errors.New("Đợi tác vụ đang ghi tệp kết thúc rồi thử lại")
	}
	defer s.otaGate.Unlock()
	s.otaMu.Lock()
	defer s.otaMu.Unlock()
	if s.ota.State != "ready" || s.otaApplying {
		return errors.New("Gói cập nhật chưa sẵn sàng")
	}
	s.mu.Lock()
	busy := false
	for _, t := range s.tasks {
		if t.State == "running" || t.State == "queued" || t.State == "paused" {
			busy = true
		}
	}
	for _, u := range s.uploads {
		if u.Busy || u.State == "pending" || u.State == "accepted" || u.State == "paused" {
			busy = true
		}
	}
	s.mu.Unlock()
	if busy {
		return errors.New("Hãy hoàn tất hoặc hủy các tác vụ chép/di chuyển/nhận tệp trước khi cập nhật")
	}
	if _, e := readOTAPlan(s.appDir(), "pending.json"); e != nil {
		return e
	}
	if st, e := os.Stat(filepath.Join(s.otaDir(), "helper")); e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0111 == 0 {
		return errors.New("Công cụ cài đặt chưa sẵn sàng; hãy tải lại gói cập nhật")
	}
	var e error

	if e = os.WriteFile(filepath.Join(s.otaDir(), "apply.request"), []byte("apply\n"), 0600); e != nil {
		return e
	}
	if e = syncDir(s.otaDir()); e != nil {
		return e
	}
	s.otaApplying = true
	s.ota.State = "applying"
	s.ota.Message = "Đang đóng ứng dụng để cập nhật. Vui lòng giữ máy bật."
	return nil
}
func otaResult(app, message string) {
	atomicJSON(filepath.Join(app, "data", "ota", "result.json"), map[string]string{"message": message})
}
func rollbackOTA(app string, p otaPlan) error {
	for _, f := range p.Files {
		target, e := otaTarget(app, p.ROM, f.Name)
		if e != nil {
			return e
		}
		root := app
		if f.Name == "@knulli-entry" {
			root = filepath.Dir(app)
		}
		if e = noLinkParents(root, target); e != nil {
			return e
		}
		if f.HadOld {
			if e = copyAtomic(otaBackupFile(app, f.Name), target, os.FileMode(f.OldMode)); e != nil {
				return e
			}
		} else {
			if e = os.Remove(target); e != nil && !os.IsNotExist(e) {
				return e
			}
		}
	}
	return nil
}
func recoverOTA(app string) error {
	p, e := readOTAPlan(app, "journal.json")
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	if p.Phase == "committed" {
		os.Remove(filepath.Join(app, "data", "ota", "apply.request"))
		return nil
	}
	if p.Phase != "applying" {
		return errors.New("Trạng thái phục hồi OTA không hợp lệ")
	}
	if e = rollbackOTA(app, p); e != nil {
		return e
	}
	os.Remove(filepath.Join(app, "data", "ota", "journal.json"))
	os.Remove(filepath.Join(app, "data", "ota", "apply.request"))
	os.Remove(filepath.Join(app, "data", "ota", "pending.json"))
	otaResult(app, "Đã phục hồi bản cũ do cập nhật bị gián đoạn.")
	return nil
}
func applyOTA(app string) error { return applyOTAWithVersionCheck(app, checkOTAVersions) }
func applyOTAWithVersionCheck(app string, versionCheck func(string, otaPlan) error) (err error) {
	dir := filepath.Join(app, "data", "ota")
	journalStarted := false
	defer func() {
		if err != nil && !journalStarted {
			otaResult(app, "Chưa cài cập nhật; ứng dụng cũ được giữ nguyên. "+err.Error())
			os.Remove(filepath.Join(dir, "pending.json"))
		}
	}()
	defer os.Remove(filepath.Join(dir, "apply.request"))
	if err = recoverOTA(app); err != nil {
		return err
	}
	p, err := readOTAPlan(app, "pending.json")
	if err != nil {
		return err
	}
	for _, f := range p.Files {
		h, e := fileSHA(otaStageFile(app, f.Name))
		if e != nil || h != f.SHA256 {
			return fmt.Errorf("Tệp chờ cập nhật bị thay đổi: %s", f.Name)
		}
	}
	// Version checks do not initialize the GPU. They catch loader/ABI errors before
	// changing any live application file.
	if err = versionCheck(app, p); err != nil {
		return err
	}

	backup := filepath.Join(dir, "backup")
	if err = os.RemoveAll(backup); err != nil {
		return err
	}
	if err = os.MkdirAll(backup, 0700); err != nil {
		return err
	}
	for i, f := range p.Files {
		target, e := otaTarget(app, p.ROM, f.Name)
		if e != nil {
			return e
		}
		root := app
		if f.Name == "@knulli-entry" {
			root = filepath.Dir(app)
		}
		if e = noLinkParents(root, target); e != nil {
			return e
		}
		st, e := os.Lstat(target)
		if e == nil {
			if !st.Mode().IsRegular() {
				return errors.New("Tệp ứng dụng hiện tại bất thường")
			}
			if e = copyAtomic(target, otaBackupFile(app, f.Name), st.Mode()); e != nil {
				return e
			}
			p.Files[i].HadOld = true
			p.Files[i].OldMode = uint32(st.Mode().Perm())
		} else if !os.IsNotExist(e) {
			return e
		}
	}
	// Install launch wrappers last. Either old or new launcher can recover the
	// durable journal through the private helper before checking package hashes.
	sort.SliceStable(p.Files, func(i, j int) bool {
		rank := func(n string) int {
			if n == "@knulli-entry" {
				return 4
			}
			if n == "mux_launch.sh" {
				return 3
			}
			if n == "launch.sh" {
				return 2
			}
			if n == "nxt-file-worker" {
				return 1
			}
			return 0
		}
		return rank(p.Files[i].Name) < rank(p.Files[j].Name)
	})
	if err = syncTreeDirs(backup); err != nil {
		return err
	}
	p.Phase = "applying"
	if err = atomicJSON(filepath.Join(dir, "journal.json"), p); err != nil {
		return err
	}
	if err = syncDir(dir); err != nil {
		return err
	}
	journalStarted = true
	defer func() {
		if err != nil {
			if e := rollbackOTA(app, p); e == nil {
				os.Remove(filepath.Join(dir, "journal.json"))
				os.Remove(filepath.Join(dir, "pending.json"))
				otaResult(app, "Cập nhật chưa thành công; đã giữ lại bản cũ. "+err.Error())
			} else {
				otaResult(app, "Cần phục hồi OTA khi mở lại: "+e.Error())
			}
		}
	}()
	for _, f := range p.Files {
		target, e := otaTarget(app, p.ROM, f.Name)
		if e != nil {
			return e
		}
		if err = copyAtomic(otaStageFile(app, f.Name), target, os.FileMode(f.Mode)); err != nil {
			return err
		}
	}
	for _, f := range p.Files {
		target, _ := otaTarget(app, p.ROM, f.Name)
		h, e := fileSHA(target)
		if e != nil || h != f.SHA256 {
			return errors.New("Kiểm tra sau cập nhật không khớp; đang phục hồi bản cũ")
		}
	}
	p.Phase = "committed"
	if err = atomicJSON(filepath.Join(dir, "journal.json"), p); err != nil {
		return err
	}
	if err = syncDir(dir); err != nil {
		return err
	}
	otaResult(app, "Cập nhật thành công lên phiên bản "+p.Version+". Dữ liệu đã được giữ lại.")
	os.Remove(filepath.Join(dir, "pending.json"))
	os.Remove(filepath.Join(dir, "download.zip"))
	return nil
}
func trustedOTAApp(app string) (string, error) {
	absolute, e := filepath.Abs(app)
	if e != nil {
		return "", e
	}
	absolute, e = filepath.EvalSymlinks(absolute)
	if e != nil {
		return "", e
	}
	exe, e := os.Executable()
	if e != nil {
		return "", e
	}
	exe, e = filepath.EvalSymlinks(exe)
	if e != nil {
		return "", e
	}
	if exe != filepath.Join(absolute, "data", "ota", "helper") && exe != filepath.Join(absolute, "nxt-file-worker") {
		return "", errors.New("Chỉ chạy công cụ OTA từ chính thư mục ứng dụng")
	}
	return absolute, nil
}

func checkOTAVersions(app string, p otaPlan) error {
	dir := filepath.Join(app, "data", "ota")
	for _, n := range []string{"nxt-file.elf", "nxt-file-worker"} {
		ctx, cancel := context.WithTimeout(context.Background(), 8_000_000_000)
		arg := "--version"
		if n == "nxt-file-worker" {
			arg = "-version"
		}
		cmd := exec.CommandContext(ctx, otaStageFile(app, n), arg)
		cmd.Dir = filepath.Join(dir, "stage")
		cmd.Env = append(os.Environ(), "LD_LIBRARY_PATH="+filepath.Join(dir, "stage", "lib")+":"+os.Getenv("LD_LIBRARY_PATH"))
		out, e := cmd.CombinedOutput()
		cancel()
		matched := false
		for _, field := range strings.Fields(string(out)) {
			if field == p.Version {
				matched = true
			}
		}
		if e != nil || !matched {
			return fmt.Errorf("Bản mới không nạp được %s: %s", n, strings.TrimSpace(string(out)))
		}
	}
	return nil
}
