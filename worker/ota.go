// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const defaultOTARepository = "SpringThong/NXT-Retro-File"
const maxOTANotes = 128 * 1024
const maxOTAZip = 128 * 1024 * 1024

type OTAStatus struct {
	State      string `json:"state"`
	Current    string `json:"current"`
	Latest     string `json:"latest"`
	ROM        string `json:"rom"`
	Repository string `json:"repository"`
	Published  string `json:"published"`
	Notes      string `json:"notes"`
	Message    string `json:"message"`
	Error      string `json:"error"`
	Size       int64  `json:"size"`
	Done       int64  `json:"done"`
	Available  bool   `json:"available"`
}
type githubAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}
type githubRelease struct {
	Tag        string        `json:"tag_name"`
	Body       string        `json:"body"`
	Published  string        `json:"published_at"`
	Draft      bool          `json:"draft"`
	Prerelease bool          `json:"prerelease"`
	Assets     []githubAsset `json:"assets"`
}

var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}/[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)
var stableVersionPattern = regexp.MustCompile(`^v?([0-9]+(?:\.[0-9]+){1,3})$`)

func numericVersion(s string) (string, []uint64, error) {
	m := stableVersionPattern.FindStringSubmatch(s)
	if m == nil || len(m[1]) > 32 {
		return "", nil, errors.New("Phiên bản phát hành phải có dạng v1.2 hoặc v1.2.3")
	}
	out := []uint64{}
	for _, v := range strings.Split(m[1], ".") {
		n, e := strconv.ParseUint(v, 10, 32)
		if e != nil {
			return "", nil, e
		}
		out = append(out, n)
	}
	return m[1], out, nil
}
func newerVersion(a, b string) bool {
	_, x, e := numericVersion(a)
	_, y, f := numericVersion(b)
	if e != nil || f != nil {
		return false
	}
	for i := 0; i < 4; i++ {
		var n, m uint64
		if i < len(x) {
			n = x[i]
		}
		if i < len(y) {
			m = y[i]
		}
		if n != m {
			return n > m
		}
	}
	return false
}
func (s *Server) appDir() string { return filepath.Dir(s.data) }
func (s *Server) otaDir() string { return filepath.Join(s.data, "ota") }
func (s *Server) initOTA() {
	repo := defaultOTARepository
	var config struct {
		Repository string `json:"repository"`
	}
	if b, e := os.ReadFile(filepath.Join(s.appDir(), "ota.json")); e == nil && len(b) < 4096 && json.Unmarshal(b, &config) == nil && repositoryPattern.MatchString(config.Repository) {
		repo = config.Repository
	}
	notes := ""
	if b, e := os.ReadFile(filepath.Join(s.appDir(), "assets", "release-notes.txt")); e == nil && len(b) <= maxOTANotes {
		notes = string(b)
	}
	s.ota = OTAStatus{State: "idle", Current: version, ROM: s.rom.Name, Repository: repo, Notes: notes, Message: "A Kiểm tra bản cập nhật từ GitHub"}
	var result struct {
		Message string `json:"message"`
	}
	if b, e := os.ReadFile(filepath.Join(s.otaDir(), "result.json")); e == nil && json.Unmarshal(b, &result) == nil {
		s.ota.Message = result.Message
	}
	roots, _ := x509.SystemCertPool()
	if roots == nil {
		roots = x509.NewCertPool()
	}
	if b, e := os.ReadFile(filepath.Join(s.appDir(), "assets", "cacert.pem")); e == nil {
		roots.AppendCertsFromPEM(b)
	}
	tr := &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: 12 * time.Second, KeepAlive: 30 * time.Second}).DialContext, TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 25 * time.Second, MaxIdleConns: 2}
	s.otaClient = &http.Client{Transport: tr, Timeout: 10 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("GitHub chuyển hướng quá nhiều")
		}
		h := strings.ToLower(r.URL.Hostname())
		if r.URL.Scheme != "https" || !(h == "github.com" || h == "api.github.com" || strings.HasSuffix(h, ".githubusercontent.com")) {
			return errors.New("Đích tải cập nhật không thuộc GitHub")
		}
		return nil
	}}
	var saved struct {
		Status OTAStatus   `json:"status"`
		Asset  githubAsset `json:"asset"`
	}
	if b, e := os.ReadFile(filepath.Join(s.otaDir(), "release.json")); e == nil && len(b) < 512*1024 && json.Unmarshal(b, &saved) == nil {
		if plan, e := readOTAPlan(s.appDir(), "pending.json"); e == nil && plan.ROM == s.rom.Key && plan.Version == saved.Status.Latest && newerVersion(plan.Version, version) && saved.Status.Repository == repo && len(saved.Status.Notes) <= maxOTANotes {
			s.ota = saved.Status
			s.ota.Current = version
			s.ota.State = "ready"
			s.ota.Error = ""
			s.ota.Message = "Gói đã tải và kiểm tra. A để cài đặt và mở lại."
			s.otaAsset = saved.Asset
		}
	}

}
func (s *Server) otaSnapshot() OTAStatus { s.otaMu.Lock(); defer s.otaMu.Unlock(); return s.ota }
func (s *Server) otaBusyLocked() bool {
	return s.ota.State == "checking" || s.ota.State == "downloading" || s.ota.State == "preparing" || s.otaApplying
}
func (s *Server) otaRequest(ctx context.Context, target string) (*http.Response, error) {
	r, e := http.NewRequestWithContext(ctx, "GET", target, nil)
	if e != nil {
		return nil, e
	}
	r.Header.Set("User-Agent", "NXT-Retro-File/"+version)
	r.Header.Set("Accept", "application/vnd.github+json")
	return s.otaClient.Do(r)
}
func (s *Server) otaFail(e error) {
	s.otaMu.Lock()
	defer s.otaMu.Unlock()
	s.otaCancel = nil
	s.ota.State = "error"
	s.ota.Error = e.Error()
	s.ota.Message = "Chưa cập nhật. Ứng dụng hiện tại vẫn được giữ nguyên."
}
func (s *Server) otaCheckFail(ctx context.Context, e error) {
	if errors.Is(ctx.Err(), context.Canceled) {
		s.otaMu.Lock()
		s.ota.State = "idle"
		if s.ota.Available {
			s.ota.State = "available"
		}
		s.ota.Message = "Đã hủy kiểm tra cập nhật."
		s.ota.Error = ""
		s.otaCancel = nil
		s.otaMu.Unlock()
		return
	}
	s.otaFail(e)
}
func readableReleaseNotes(v string) string {
	v = strings.ReplaceAll(v, "\r\n", "\n")
	lines := strings.Split(v, "\n")
	for i, line := range lines {
		line = strings.TrimRight(line, " \t\r")
		if strings.HasPrefix(line, "#") {
			line = strings.TrimLeft(line, "# ")
		}
		line = strings.ReplaceAll(line, "**", "")
		line = strings.ReplaceAll(line, "__", "")
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}
func (s *Server) otaCheck() error {
	s.otaMu.Lock()
	if s.otaBusyLocked() {
		s.otaMu.Unlock()
		return errors.New("Đang xử lý cập nhật; vui lòng đợi")
	}
	s.ota.State = "checking"
	s.ota.Error = ""
	s.ota.Message = "Đang kiểm tra GitHub Releases…"
	repo := s.ota.Repository
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	s.otaCancel = cancel
	s.otaMu.Unlock()
	go func() {
		defer cancel()
		resp, e := s.otaRequest(ctx, "https://api.github.com/repos/"+repo+"/releases/latest")
		if e != nil {
			s.otaCheckFail(ctx, fmt.Errorf("Không kiểm tra được GitHub; kiểm tra Wi-Fi và ngày giờ máy: %w", e))
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode == 404 {
			s.otaMu.Lock()
			s.ota.State = "idle"
			s.ota.Available = false
			s.ota.Message = "Repo chưa có bản phát hành ổn định. Hãy tạo GitHub Release và đính kèm các ZIP."
			s.otaCancel = nil
			s.otaMu.Unlock()
			return
		}
		if resp.StatusCode != 200 {
			s.otaCheckFail(ctx, fmt.Errorf("GitHub trả mã %d; thử lại sau nếu bị giới hạn yêu cầu", resp.StatusCode))
			return
		}
		b, e := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024+1))
		if e != nil || len(b) > 2*1024*1024 {
			s.otaCheckFail(ctx, errors.New("Dữ liệu phát hành không hợp lệ hoặc quá lớn"))
			return
		}
		var release githubRelease
		if json.Unmarshal(b, &release) != nil || release.Draft || release.Prerelease {
			s.otaCheckFail(ctx, errors.New("Chỉ nhận GitHub Release ổn định, đã Publish"))
			return
		}
		latest, _, e := numericVersion(release.Tag)
		if e != nil {
			s.otaCheckFail(ctx, e)
			return
		}
		if len(release.Body) > maxOTANotes {
			s.otaCheckFail(ctx, errors.New("Nội dung thay đổi vượt 128 KiB; hãy rút gọn ghi chú phát hành"))
			return
		}
		if strings.TrimSpace(release.Body) == "" || strings.ContainsRune(release.Body, 0) {
			s.otaCheckFail(ctx, errors.New("Release chưa ghi nội dung thay đổi; tác giả cần bổ sung trước khi cập nhật"))
			return
		}
		notes := readableReleaseNotes(release.Body)
		available := newerVersion(latest, version)
		var selected githubAsset
		if available {
			wanted := fmt.Sprintf("NXT_Retro_File_v%s_BrickPro_%s.zip", latest, s.otaSlug())
			for _, asset := range release.Assets {
				if asset.Name == wanted {
					if selected.Name != "" {
						s.otaCheckFail(ctx, errors.New("Release có gói ROM bị trùng tên"))
						return
					}
					selected = asset
				}
			}
			if selected.Name == "" {
				s.otaCheckFail(ctx, fmt.Errorf("Release %s chưa có gói %s", latest, wanted))
				return
			}
			if selected.Size <= 0 || selected.Size > maxOTAZip || !validAssetURL(selected.URL, repo, release.Tag, selected.Name) {
				s.otaCheckFail(ctx, errors.New("Đường dẫn hoặc dung lượng gói cập nhật không hợp lệ"))
				return
			}
			if !validDigest(selected.Digest) {
				for _, asset := range release.Assets {
					if asset.Name == "SHA256SUMS" && asset.Size > 0 && asset.Size <= 65536 && validAssetURL(asset.URL, repo, release.Tag, asset.Name) {
						selected.Digest = s.fetchChecksum(ctx, asset.URL, selected.Name)
						break
					}
				}
				if !validDigest(selected.Digest) {
					s.otaCheckFail(ctx, errors.New("Gói chưa có SHA-256. Upload lại ZIP hoặc đính kèm SHA256SUMS."))
					return
				}
			}
		}
		if ctx.Err() != nil {
			s.otaCheckFail(ctx, ctx.Err())
			return
		}
		s.otaMu.Lock()
		next := s.ota
		s.otaMu.Unlock()
		next.Latest = latest
		next.Published = release.Published
		next.Notes = notes
		next.Available = available
		next.Size = selected.Size
		next.Done = 0
		if available {
			next.State = "available"
			next.Message = "Có bản mới. Đọc thay đổi rồi bấm Y để tải."
		} else {
			next.State = "current"
			next.Message = "Bạn đang dùng phiên bản mới nhất."
		}
		// Publish availability only after the full release notes are durable.
		// Otherwise a fast download/reopen can outrun this background write.
		if available {
			if e = os.MkdirAll(s.otaDir(), 0700); e == nil {
				e = atomicJSON(filepath.Join(s.otaDir(), "release.json"), struct {
					Status OTAStatus   `json:"status"`
					Asset  githubAsset `json:"asset"`
				}{next, selected})
			}
			if e != nil {
				s.otaCheckFail(ctx, e)
				return
			}
		}
		if ctx.Err() != nil {
			s.otaCheckFail(ctx, ctx.Err())
			return
		}
		s.otaMu.Lock()
		s.ota = next
		s.otaAsset = selected
		s.otaCancel = nil
		s.otaMu.Unlock()

	}()
	return nil
}
func validAssetURL(raw, repo, tag, name string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.Host == "github.com" && u.User == nil && u.Path == "/"+repo+"/releases/download/"+tag+"/"+name && u.RawQuery == "" && u.Fragment == ""
}
func validDigest(v string) bool {
	if !strings.HasPrefix(v, "sha256:") || len(v) != 71 {
		return false
	}
	_, e := hex.DecodeString(v[7:])
	return e == nil
}
func (s *Server) fetchChecksum(ctx context.Context, target, name string) string {
	resp, e := s.otaRequest(ctx, target)
	if e != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return ""
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if e != nil || len(b) > 65536 {
		return ""
	}
	found := ""
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			v := "sha256:" + f[0]
			if found != "" && found != v {
				return ""
			}
			found = v
		}
	}
	return found
}
func (s *Server) otaSlug() string {
	return map[string]string{"nxredux": "NXRedux", "nextui": "NextUI", "stock": "Stock", "muos": "muOS", "knulli": "KNULLI"}[s.rom.Key]
}
func (s *Server) otaZipPrefix() string {
	return map[string]string{"nxredux": "Tools/NXT Retro File.pak/", "nextui": "Tools/tg5040/NXT Retro File.pak/", "stock": "Apps/NXT_Retro_File/", "muos": "MUOS/application/NXT_Retro_File/", "knulli": "roms/ports/NXT_Retro_File/"}[s.rom.Key]
}

type otaDownloadWriter struct {
	s    *Server
	file io.Writer
	hash io.Writer
	done int64
}

func (w *otaDownloadWriter) Write(b []byte) (int, error) {
	n, e := w.file.Write(b)
	if n > 0 {
		w.hash.Write(b[:n])
		w.done += int64(n)
		w.s.otaMu.Lock()
		w.s.ota.Done = w.done
		w.s.otaMu.Unlock()
	}
	return n, e
}
func (s *Server) otaDownload() error {
	s.otaMu.Lock()
	if s.otaBusyLocked() || !s.ota.Available || s.otaAsset.Name == "" {
		s.otaMu.Unlock()
		return errors.New("Hãy kiểm tra bản cập nhật trước")
	}
	asset := s.otaAsset
	latest := s.ota.Latest
	s.ota.State = "downloading"
	s.ota.Error = ""
	s.ota.Done = 0
	s.ota.Message = "Đang tải đúng gói ROM…"
	ctx, cancel := context.WithCancel(context.Background())
	s.otaCancel = cancel
	s.otaMu.Unlock()
	go func() {
		defer cancel()
		dir := s.otaDir()
		if e := os.MkdirAll(dir, 0700); e != nil {
			s.otaFail(e)
			return
		}
		part := filepath.Join(dir, "download.part")
		defer os.Remove(part)
		resp, e := s.otaRequest(ctx, asset.URL)
		if e != nil {
			s.otaDownloadFail(e, ctx)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			s.otaFail(fmt.Errorf("Tải gói thất bại (HTTP %d)", resp.StatusCode))
			return
		}
		if e = requireOTAFree(dir, asset.Size*4+64*1024*1024); e != nil {
			s.otaFail(e)
			return
		}
		f, e := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
		if e != nil {
			s.otaFail(e)
			return
		}
		h := sha256.New()
		w := &otaDownloadWriter{s: s, file: f, hash: h}
		n, e := io.CopyBuffer(w, io.LimitReader(resp.Body, asset.Size+1), make([]byte, 64*1024))
		if e == nil {
			e = f.Sync()
		}
		f.Close()
		if e != nil {
			s.otaDownloadFail(e, ctx)
			return
		}
		if n != asset.Size || hex.EncodeToString(h.Sum(nil)) != strings.ToLower(asset.Digest[7:]) {
			s.otaFail(errors.New("Gói tải về thiếu dữ liệu hoặc sai SHA-256; chưa cài đặt"))
			return
		}
		if ctx.Err() != nil {
			s.otaDownloadFail(ctx.Err(), ctx)
			return
		}
		zipPath := filepath.Join(dir, "download.zip")
		if e = os.Rename(part, zipPath); e != nil {
			s.otaFail(e)
			return
		}
		s.otaMu.Lock()
		s.ota.State = "preparing"
		s.ota.Message = "Đang kiểm tra gói, phiên bản và cấu trúc ROM…"
		s.otaMu.Unlock()
		if e = s.prepareOTA(ctx, zipPath, latest); e != nil {
			s.otaDownloadFail(e, ctx)
			return
		}
		if ctx.Err() != nil {
			os.Remove(filepath.Join(s.otaDir(), "pending.json"))
			os.RemoveAll(filepath.Join(s.otaDir(), "stage"))
			s.otaDownloadFail(ctx.Err(), ctx)
			return
		}

		s.otaMu.Lock()
		s.ota.State = "ready"
		s.ota.Message = "Đã tải và kiểm tra xong. A để cài đặt và mở lại ứng dụng."
		s.otaCancel = nil
		s.otaMu.Unlock()
	}()
	return nil
}
func (s *Server) otaDownloadFail(e error, ctx context.Context) {
	if errors.Is(ctx.Err(), context.Canceled) {
		s.otaMu.Lock()
		s.ota.State = "available"
		s.ota.Message = "Đã hủy tải. Chưa thay đổi ứng dụng."
		s.ota.Error = ""
		s.otaCancel = nil
		s.otaMu.Unlock()
		return
	}
	s.otaFail(e)
}
func (s *Server) otaRoutes(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/native/ota/") {
		return false
	}
	if r.Method == "GET" && r.URL.Path == "/native/ota/state" {
		reply(w, s.otaSnapshot())
		return true
	}
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", 405)
		return true
	}
	var e error
	switch r.URL.Path {
	case "/native/ota/check":
		e = s.otaCheck()
	case "/native/ota/download":
		e = s.otaDownload()
	case "/native/ota/cancel":
		s.otaMu.Lock()
		if s.otaCancel != nil {
			s.otaCancel()
		}
		s.otaMu.Unlock()
	case "/native/ota/apply":
		e = s.armOTAApply()
	default:
		http.NotFound(w, r)
		return true
	}
	if e != nil {
		fail(w, e)
	} else {
		reply(w, map[string]bool{"ok": true})
	}
	return true
}
