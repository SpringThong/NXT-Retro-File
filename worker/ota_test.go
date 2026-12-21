// SPDX-License-Identifier: MIT
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type otaRewriteTransport struct {
	base   http.RoundTripper
	target *url.URL
}

func (p otaRewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	q := r.Clone(r.Context())
	u := *r.URL
	u.Scheme = p.target.Scheme
	u.Host = p.target.Host
	q.URL = &u
	q.Host = p.target.Host
	return p.base.RoundTrip(q)
}
func otaHTTP(t *testing.T, s *Server, fn http.HandlerFunc) {
	t.Helper()
	server := httptest.NewTLSServer(fn)
	t.Cleanup(server.Close)
	client := server.Client()
	target, _ := url.Parse(server.URL)
	client.Transport = otaRewriteTransport{client.Transport, target}
	s.otaClient = client
}
func waitOTA(t *testing.T, s *Server, states ...string) OTAStatus {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		v := s.otaSnapshot()
		for _, state := range states {
			if v.State == state {
				return v
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("OTA timeout", s.otaSnapshot())
	return OTAStatus{}
}
func otaTestZip(t *testing.T, s *Server, version string, change func(map[string][]byte)) []byte {
	t.Helper()
	elf := make([]byte, 64)
	copy(elf, []byte{127, 'E', 'L', 'F', 2, 1, 1})
	elf[18] = 183
	metadata := map[string]any{"app": "NXT Retro File", "version": version, "rom": s.rom.Name, "architecture": "aarch64"}
	if deviceKey() == "smartpros" {
		metadata["device_key"] = "smartpros"
		metadata["physical_canvas"] = []int{1280, 720}
	}
	info, _ := json.Marshal(metadata)
	payload := map[string][]byte{"launch.sh": []byte("#!/bin/sh\n"), "nxt-file.elf": elf, "nxt-file-worker": elf, "rom.conf": []byte(fmt.Sprintf("NXT_FILE_ROM='%s'\nNXT_ROM_KEY='%s'\n", s.rom.Name, s.rom.Key)), "ota.json": []byte(`{"repository":"SpringThong/NXT-Retro-File"}`), "pak.json": []byte(`{"version":"` + version + `"}`), "build-info.json": info, "assets/sans.ttf": []byte("font"), "assets/sans-bold.ttf": []byte("bold"), "assets/symbols.ttf": []byte("symbols"), "assets/icons.bmp": []byte("icons"), "lib/libnxt-file-player.so": elf, "lib/libnxt-file-doc.so": elf}
	if s.rom.Key == "stock" {
		payload["config.json"] = []byte(`{"launch":"launch.sh"}`)
	}
	if s.rom.Key == "muos" {
		payload["mux_launch.sh"] = []byte("#!/bin/sh\n")
	}
	if change != nil {
		change(payload)
	}
	var sums strings.Builder
	for n, b := range payload {
		h := sha256.Sum256(b)
		fmt.Fprintf(&sums, "%x  %s\n", h, n)
	}
	payload["checksums.sha256"] = []byte(sums.String())
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for n, b := range payload {
		w, e := z.Create(s.otaZipPrefix() + n)
		if e != nil {
			t.Fatal(e)
		}
		w.Write(b)
	}
	if s.rom.Key == "knulli" {
		w, _ := z.Create("roms/ports/NXT Retro File.sh")
		w.Write([]byte("#!/bin/sh\n"))
	}
	z.Close()
	return out.Bytes()
}
func otaTestRelease(s *Server, v, notes string, payload []byte) githubRelease {
	h := sha256.Sum256(payload)
	name := s.otaAssetName(v)
	return githubRelease{Tag: "v" + v, Body: notes, Published: "2026-11-28T10:00:00Z", Assets: []githubAsset{{Name: name, URL: "https://github.com/" + defaultOTARepository + "/releases/download/v" + v + "/" + name, Size: int64(len(payload)), Digest: "sha256:" + hex.EncodeToString(h[:])}}}
}
func serveOTA(s *Server, release githubRelease, payload []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/"+defaultOTARepository+"/releases/latest" {
			json.NewEncoder(w).Encode(release)
			return
		}
		w.Write(payload)
	}
}

func TestOTAVersionAndAssetPinning(t *testing.T) {
	for _, p := range [][3]string{{"1.10", "1.9", "yes"}, {"1.1.1", "1.1", "yes"}, {"1.1.0", "1.1", "no"}, {"1.0", "1.1", "no"}, {"1.2-beta", "1.1", "no"}} {
		if newerVersion(p[0], p[1]) != (p[2] == "yes") {
			t.Fatal(p)
		}
	}
	good := "https://github.com/SpringThong/NXT-Retro-File/releases/download/v1.2/file.zip"
	if !validAssetURL(good, defaultOTARepository, "v1.2", "file.zip") {
		t.Fatal("valid asset rejected")
	}
	for _, bad := range []string{strings.Replace(good, "https:", "http:", 1), strings.Replace(good, "github.com", "example.com", 1), good + "?token=x", strings.Replace(good, "NXT-Retro-File", "another", 1)} {
		if validAssetURL(bad, defaultOTARepository, "v1.2", "file.zip") {
			t.Fatal("unpinned asset accepted", bad)
		}
	}
}
func TestOTAAllROMPackagesPreserveCompleteNotes(t *testing.T) {
	for _, rom := range []string{"NX Redux", "NextUI", "Stock", "muOS", "KNULLI"} {
		t.Run(rom, func(t *testing.T) {
			t.Setenv("NXT_FILE_ROM", rom)
			r := newRig(t)
			payload := otaTestZip(t, r.s, "99.0", nil)
			notes := strings.Repeat("- Thay đổi tiếng Việt: Nguyễn Xuân Thông, tạm dừng, khôi phục.\n", 1000) + "DÒNG CUỐI KHÔNG BỊ CẮT"
			release := otaTestRelease(r.s, "99.0", notes, payload)
			otaHTTP(t, r.s, serveOTA(r.s, release, payload))
			if e := r.s.otaCheck(); e != nil {
				t.Fatal(e)
			}
			status := waitOTA(t, r.s, "available", "error")
			if status.State != "available" || status.Notes != readableReleaseNotes(notes) {
				t.Fatal("release notes lost", status.State, status.Error, len(status.Notes), len(notes))
			}
			if c, _ := r.req(t, false, "POST", "/native/ota/download", map[string]any{}, ""); c == 200 {
				t.Fatal("LAN could update application")
			}
			if e := r.s.otaDownload(); e != nil {
				t.Fatal(e)
			}
			status = waitOTA(t, r.s, "ready", "error")
			if status.State != "ready" {
				t.Fatal(status.Error)
			}
			plan, e := readOTAPlan(r.s.appDir(), "pending.json")
			if e != nil || plan.Version != "99.0" || plan.ROM != r.s.rom.Key {
				t.Fatal(plan, e)
			}
			// Reopen state using the same private data: both package and notes survive.
			r.s.initOTA()
			if got := r.s.otaSnapshot(); got.State != "ready" || got.Notes != readableReleaseNotes(notes) {
				t.Fatal("ready update not resumed", got.State)
			}
		})
	}
}
func TestOTAMissingNotesWrongROMAndDigestFailClosed(t *testing.T) {
	for _, kind := range []string{"notes", "asset", "digest", "rom", "arch"} {
		t.Run(kind, func(t *testing.T) {
			r := newRig(t)
			payload := otaTestZip(t, r.s, "99.0", func(m map[string][]byte) {
				if kind == "rom" {
					m["build-info.json"] = []byte(`{"app":"NXT Retro File","version":"99.0","rom":"Stock","architecture":"aarch64"}`)
				}
				if kind == "arch" {
					m["nxt-file.elf"][18] = 62
				}
			})
			release := otaTestRelease(r.s, "99.0", "- Cập nhật rõ ràng.", payload)
			switch kind {
			case "notes":
				release.Body = ""
			case "asset":
				release.Assets[0].Name = "wrong.zip"
			case "digest":
				release.Assets[0].Digest = "sha256:" + strings.Repeat("0", 64)
			}
			otaHTTP(t, r.s, serveOTA(r.s, release, payload))
			if e := r.s.otaCheck(); e != nil {
				t.Fatal(e)
			}
			got := waitOTA(t, r.s, "available", "error")
			if got.State == "available" {
				r.s.otaDownload()
				got = waitOTA(t, r.s, "ready", "error")
			}
			if got.State != "error" {
				t.Fatal("invalid OTA accepted", kind, got.State)
			}
			if _, e := os.Stat(filepath.Join(r.s.otaDir(), "pending.json")); !os.IsNotExist(e) {
				t.Fatal("invalid update staged", e)
			}
		})
	}
}
func TestOTACancelDownloadDoesNotChangeLiveFiles(t *testing.T) {
	r := newRig(t)
	payload := otaTestZip(t, r.s, "99.0", nil)
	release := otaTestRelease(r.s, "99.0", "- Hủy tải vẫn giữ bản cũ.", payload)
	started := make(chan struct{})
	otaHTTP(t, r.s, func(w http.ResponseWriter, q *http.Request) {
		if strings.HasPrefix(q.URL.Path, "/repos/") {
			json.NewEncoder(w).Encode(release)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		w.Write(payload[:10])
		w.(http.Flusher).Flush()
		close(started)
		<-q.Context().Done()
	})
	r.s.otaCheck()
	waitOTA(t, r.s, "available")
	r.s.otaDownload()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("download did not start")
	}
	r.s.otaMu.Lock()
	r.s.otaCancel()
	r.s.otaMu.Unlock()
	got := waitOTA(t, r.s, "available", "error")
	if got.State != "available" {
		t.Fatal(got.Error)
	}
	if _, e := os.Stat(filepath.Join(r.s.otaDir(), "apply.request")); !os.IsNotExist(e) {
		t.Fatal("canceled update armed")
	}
}
func makeOTAPlanFixture(t *testing.T, rom string) (string, otaPlan, map[string][]byte) {
	t.Helper()
	app := filepath.Join(t.TempDir(), "App")
	os.MkdirAll(filepath.Join(app, "data", "ota"), 0700)
	old := map[string][]byte{"assets/a.txt": []byte("original A"), "assets/b.txt": []byte("original B"), "launch.sh": []byte("old launcher")}
	p := otaPlan{Version: "99.0", ROM: rom}
	newFiles := map[string][]byte{"assets/a.txt": []byte("new A"), "assets/b.txt": []byte("new B"), "assets/new.txt": []byte("new only"), "launch.sh": []byte("new launcher")}
	if rom == "knulli" {
		old["@knulli-entry"] = []byte("old entry")
		newFiles["@knulli-entry"] = []byte("new entry")
	}
	for n, b := range old {
		target, _ := otaTarget(app, rom, n)
		os.MkdirAll(filepath.Dir(target), 0755)
		os.WriteFile(target, b, 0600)
	}
	for n, b := range newFiles {
		target := otaStageFile(app, n)
		os.MkdirAll(filepath.Dir(target), 0755)
		os.WriteFile(target, b, 0755)
		h := sha256.Sum256(b)
		p.Files = append(p.Files, otaFile{Name: n, SHA256: hex.EncodeToString(h[:]), Mode: 0755})
	}
	atomicJSON(filepath.Join(app, "data", "ota", "pending.json"), p)
	os.WriteFile(filepath.Join(app, "data", "preferences.json"), []byte("personal data"), 0600)
	return app, p, old
}
func TestOTAApplyAndRecoveryKeepData(t *testing.T) {
	for _, rom := range []string{"nxredux", "nextui", "stock", "muos", "knulli"} {
		t.Run(rom, func(t *testing.T) {
			app, p, _ := makeOTAPlanFixture(t, rom)
			if e := applyOTAWithVersionCheck(app, func(string, otaPlan) error { return nil }); e != nil {
				t.Fatal(e)
			}
			for _, f := range p.Files {
				target, _ := otaTarget(app, rom, f.Name)
				h, e := fileSHA(target)
				if e != nil || h != f.SHA256 {
					t.Fatal("installed bytes differ", f.Name)
				}
			}
			if b, _ := os.ReadFile(filepath.Join(app, "data", "preferences.json")); string(b) != "personal data" {
				t.Fatal("user data changed")
			}
			if e := recoverOTA(app); e != nil {
				t.Fatal(e)
			}
		})
	}
	app, p, old := makeOTAPlanFixture(t, "nxredux")
	p.Phase = "applying"
	for i, f := range p.Files {
		target, _ := otaTarget(app, p.ROM, f.Name)
		if b, ok := old[f.Name]; ok {
			dest := otaBackupFile(app, f.Name)
			os.MkdirAll(filepath.Dir(dest), 0700)
			os.WriteFile(dest, b, 0600)
			p.Files[i].HadOld = true
			p.Files[i].OldMode = 0600
		}
		os.MkdirAll(filepath.Dir(target), 0755)
		os.WriteFile(target, []byte("interrupted replacement"), 0755)
	}
	atomicJSON(filepath.Join(app, "data", "ota", "journal.json"), p)
	if e := recoverOTA(app); e != nil {
		t.Fatal(e)
	}
	for n, b := range old {
		target, _ := otaTarget(app, p.ROM, n)
		got, _ := os.ReadFile(target)
		if !bytes.Equal(b, got) {
			t.Fatal("failed recovery", n)
		}
		st, _ := os.Stat(target)
		if st.Mode().Perm() != 0600 {
			t.Fatal("permissions not restored")
		}
	}
	if _, e := os.Stat(filepath.Join(app, "assets", "new.txt")); !os.IsNotExist(e) {
		t.Fatal("new partial file retained")
	}
}
func TestOTAApplyFailureRollsBack(t *testing.T) {
	app, _, old := makeOTAPlanFixture(t, "nxredux")
	e := applyOTAWithVersionCheck(app, func(app string, _ otaPlan) error { return os.Remove(otaStageFile(app, "assets/b.txt")) })
	if e == nil {
		t.Fatal("incomplete stage accepted")
	}
	for n, b := range old {
		target, _ := otaTarget(app, "nxredux", n)
		got, _ := os.ReadFile(target)
		if !bytes.Equal(b, got) {
			t.Fatal("failed rollback", n)
		}
	}
}
func TestOTAApplyRequiresIdleAndFreezesNewWrites(t *testing.T) {
	r := newRig(t)
	payload := otaTestZip(t, r.s, "99.0", nil)
	os.MkdirAll(r.s.otaDir(), 0700)
	zipPath := filepath.Join(r.s.otaDir(), "fixture.zip")
	os.WriteFile(zipPath, payload, 0600)
	if e := r.s.prepareOTA(context.Background(), zipPath, "99.0"); e != nil {
		t.Fatal(e)
	}
	r.s.otaMu.Lock()
	r.s.ota.State = "ready"
	r.s.otaMu.Unlock()
	r.s.mu.Lock()
	job := &Task{State: "paused"}
	r.s.tasks = append(r.s.tasks, job)
	r.s.mu.Unlock()
	if e := r.s.armOTAApply(); e == nil {
		t.Fatal("update armed with paused copy")
	}
	r.s.mu.Lock()
	job.State = "canceled"
	r.s.mu.Unlock()
	if e := r.s.armOTAApply(); e != nil {
		t.Fatal(e)
	}
	if c, _ := r.req(t, true, "POST", "/api/mkdir", map[string]any{"path": "/", "name": "late"}, ""); c == 200 {
		t.Fatal("write accepted after update arm")
	}
}

func TestOTACancelChecking(t *testing.T) {
	r := newRig(t)
	started := make(chan struct{})
	otaHTTP(t, r.s, func(w http.ResponseWriter, q *http.Request) { close(started); <-q.Context().Done() })
	if e := r.s.otaCheck(); e != nil {
		t.Fatal(e)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("check did not start")
	}
	r.s.otaMu.Lock()
	r.s.otaCancel()
	r.s.otaMu.Unlock()
	got := waitOTA(t, r.s, "idle", "error")
	if got.State != "idle" || got.Error != "" || !strings.Contains(got.Message, "Đã hủy") {
		t.Fatal(got)
	}
}

// Enabled by the release builder after it creates the actual distributable ZIPs.
func TestOTABuiltPackages(t *testing.T) {
	dir := os.Getenv("NXT_TEST_OTA_PACKAGES")
	if dir == "" {
		t.Skip("run by release builder against final ZIPs")
	}
	for _, rom := range []string{"NX Redux", "NextUI", "Stock", "muOS", "KNULLI"} {
		t.Run(rom, func(t *testing.T) {
			t.Setenv("NXT_FILE_ROM", rom)
			r := newRig(t)
			if e := os.MkdirAll(r.s.otaDir(), 0700); e != nil {
				t.Fatal(e)
			}
			name := fmt.Sprintf("NXT_Retro_File_v%s_BrickPro_%s.zip", version, r.s.otaSlug())
			if e := r.s.prepareOTA(context.Background(), filepath.Join(dir, name), version); e != nil {
				t.Fatal(name, e)
			}
			plan, e := readOTAPlan(r.s.appDir(), "pending.json")
			if e != nil {
				t.Fatal(e)
			}
			if plan.Version != version || plan.ROM != r.s.rom.Key || len(plan.Files) < 20 {
				t.Fatal(plan)
			}
			for _, n := range []string{"assets/donate-qr.png", "assets/cacert.pem", "assets/release-notes.txt", "ota.json"} {
				if _, e := os.Stat(otaStageFile(r.s.appDir(), n)); e != nil {
					t.Fatal(n, e)
				}
			}
			qr, _ := os.ReadFile(otaStageFile(r.s.appDir(), "assets/donate-qr.png"))
			original, _ := os.ReadFile("../assets/donate-qr.png")
			if len(qr) == 0 || !bytes.Equal(qr, original) {
				t.Fatal("QR bytes changed")
			}
			if e := applyOTAWithVersionCheck(r.s.appDir(), func(string, otaPlan) error { return nil }); e != nil {
				t.Fatal(e)
			}
			for _, f := range plan.Files {
				target, _ := otaTarget(r.s.appDir(), r.s.rom.Key, f.Name)
				sum, e := fileSHA(target)
				if e != nil || sum != f.SHA256 {
					t.Fatal(f.Name, e)
				}
			}
			t.Log("Final ZIP staging, ROM/architecture/checksums, file transaction and QR bytes passed:", name, len(plan.Files), "files")
		})
	}
}
