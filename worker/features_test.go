// SPDX-License-Identifier: MIT
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func packageZIP(t *testing.T, r *rig, name string, files map[string][]byte) {
	t.Helper()
	f, e := os.Create(filepath.Join(r.s.root, "Downloads", name))
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	for n, b := range files {
		w, e := z.Create(n)
		if e != nil {
			t.Fatal(e)
		}
		w.Write(b)
	}
	z.Close()
	f.Close()
}
func appZIP(ver string, hashOK bool) map[string][]byte {
	launch := []byte("#!/bin/sh\nexit 0\n")
	h := sha256.Sum256(launch)
	digest := hex.EncodeToString(h[:])
	if !hashOK {
		digest = strings.Repeat("0", 64)
	}
	pre := "Tools/Test.pak/"
	return map[string][]byte{pre + "launch.sh": launch, pre + "pak.json": []byte(fmt.Sprintf(`{"name":"Test","version":"%s","rom":"NX Redux"}`, ver)), pre + "checksums.sha256": []byte(digest + "  launch.sh\n"), pre + "data/default.txt": []byte("default")}
}
func installAPI(t *testing.T, r *rig, name string) string {
	t.Helper()
	c, b := r.req(t, true, "POST", "/native/zip/inspect", map[string]string{"path": "/Downloads/" + name}, "")
	if c != 200 {
		t.Fatal(c, string(b))
	}
	var p InstallPlan
	if json.Unmarshal(b, &p) != nil {
		t.Fatal(string(b))
	}
	c, b = r.req(t, true, "POST", "/native/zip/install", map[string]any{"id": p.ID, "confirm_rom": true}, "")
	if c != 200 {
		t.Fatal(c, string(b))
	}
	var v map[string]string
	json.Unmarshal(b, &v)
	return v["id"]
}
func taskResult(t *testing.T, r *rig, id string) Task {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		r.s.mu.Lock()
		var out Task
		for _, task := range r.s.tasks {
			if task.ID == id {
				out = *task
			}
		}
		r.s.mu.Unlock()
		if out.State == "done" || out.State == "error" || out.State == "canceled" {
			return out
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("task timeout", id)
	return Task{}
}
func TestInstallUpdateBackupRollbackAndHashes(t *testing.T) {
	r := newRig(t)
	packageZIP(t, r, "first.zip", appZIP("1.0", true))
	if task := taskResult(t, r, installAPI(t, r, "first.zip")); task.State != "done" {
		t.Fatal(task.Error)
	}
	app := filepath.Join(r.s.root, "Tools/Test.pak")
	os.WriteFile(filepath.Join(app, "data/prefs.json"), []byte("my settings"), 0644)
	os.WriteFile(filepath.Join(app, "old.bin"), []byte("old"), 0644)
	packageZIP(t, r, "next.zip", appZIP("2.0", true))
	if task := taskResult(t, r, installAPI(t, r, "next.zip")); task.State != "done" {
		t.Fatal(task.Error)
	}
	if r.s.appVersion("/Tools/Test.pak") != "2.0" {
		t.Fatal("new version")
	}
	b, _ := os.ReadFile(filepath.Join(app, "data/prefs.json"))
	if string(b) != "my settings" {
		t.Fatal("data lost")
	}
	if _, e := os.Stat(filepath.Join(app, "old.bin")); !os.IsNotExist(e) {
		t.Fatal("old payload was merged")
	}
	r.s.mu.Lock()
	back := r.s.backups[0]
	r.s.mu.Unlock()
	c, b := r.req(t, true, "POST", "/native/rollback", map[string]string{"id": back.ID}, "")
	if c != 200 {
		t.Fatal(string(b))
	}
	var v map[string]string
	json.Unmarshal(b, &v)
	if task := taskResult(t, r, v["id"]); task.State != "done" {
		t.Fatal(task.Error)
	}
	if r.s.appVersion("/Tools/Test.pak") != "1.0" {
		t.Fatal("rollback version")
	}
	if b, _ := os.ReadFile(filepath.Join(app, "old.bin")); string(b) != "old" {
		t.Fatal("rollback payload")
	}
	if st, e := os.Stat(filepath.Join(app, "launch.sh")); e != nil || st.Mode().Perm()&0111 == 0 {
		t.Fatal("rollback lost executable bit")
	}
	packageZIP(t, r, "bad.zip", appZIP("3.0", false))
	if task := taskResult(t, r, installAPI(t, r, "bad.zip")); task.State != "error" || !strings.Contains(task.Error, "Checksum") {
		t.Fatal(task.State, task.Error)
	}
	if r.s.appVersion("/Tools/Test.pak") != "1.0" {
		t.Fatal("checksum failure modified old app")
	}
}
func TestInstallRejectsWrongROMTraversalSelfAndWrongELF(t *testing.T) {
	r := newRig(t)
	cases := []map[string][]byte{{"Tools/Test.pak/launch.sh": []byte("ok"), "Tools/Test.pak/pak.json": []byte(`{"version":"1","rom":"Stock"}`)}, {"../bad": []byte("bad")}, {"Tools/NXT Retro File.pak/launch.sh": []byte("bad")}, {"source/main.c": []byte("code")}, {"Tools/Test.pak/launch.sh": []byte("ok"), "Tools/Test.pak/A": []byte("x"), "Tools/Test.pak/a": []byte("y")}}
	for i, files := range cases {
		name := fmt.Sprintf("bad%d.zip", i)
		packageZIP(t, r, name, files)
		if c, b := r.req(t, true, "POST", "/native/zip/inspect", map[string]string{"path": "/Downloads/" + name}, ""); c == 200 {
			t.Fatal("accepted invalid", i, string(b))
		}
	}
	files := appZIP("1", true)
	elf := make([]byte, 64)
	copy(elf, []byte{127, 'E', 'L', 'F', 2, 1, 1})
	elf[18] = 62
	files["Tools/Test.pak/test.elf"] = elf
	packageZIP(t, r, "x86.zip", files)
	if task := taskResult(t, r, installAPI(t, r, "x86.zip")); task.State != "error" {
		t.Fatal("accepted x86")
	}
	if r.s.exists("/Tools/Test.pak") {
		t.Fatal("invalid app committed")
	}
}
func TestInstallRecoveryRestoresOldApp(t *testing.T) {
	r := newRig(t)
	id := randomID()
	target := "/Tools/Test.pak"
	backup := "/.nxtfile/backups/" + id + "/app-0"
	stage := "/.nxtfile/install/" + id + "/app-0"
	r.s.ensureDirs(target)
	f, _ := r.s.openFile(target+"/old", syscall.O_WRONLY|syscall.O_CREAT, 0644)
	f.WriteString("old")
	f.Close()
	r.s.ensureDirs(filepath.ToSlash(filepath.Dir(backup)))
	r.s.moveInternal(target, backup)
	r.s.ensureDirs(target)
	f, _ = r.s.openFile(target+"/.nxt-install-id", syscall.O_WRONLY|syscall.O_CREAT, 0600)
	f.WriteString(id)
	f.Close()
	tx := InstallTxn{ID: id, Steps: []InstallStep{{Target: target, Backup: backup, Stage: stage, HadOld: true}}}
	if e := r.s.saveTxn(&tx); e != nil {
		t.Fatal(e)
	}
	s, e := newServer(r.s.root, t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	close(s.stop)
	<-s.jobsDone
	s.rootFD.Close() // unrelated data does not consume another app's journal
	// Recovery on a fresh worker using the same metadata location.
	s, e = newServer(r.s.root, r.s.data)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { close(s.stop); <-s.jobsDone; s.rootFD.Close() }()
	b, e := os.ReadFile(filepath.Join(r.s.root, "Tools/Test.pak/old"))
	if e != nil || string(b) != "old" {
		t.Fatal("recovery failed", e)
	}
}
func TestNativeOpenPinsInodeAndLANIsDenied(t *testing.T) {
	r := newRig(t)
	r.login(t)
	os.WriteFile(filepath.Join(r.s.root, "Music/a.txt"), []byte("original"), 0644)
	c, b := r.req(t, true, "POST", "/native/open", map[string]string{"path": "/Music/a.txt"}, "")
	if c != 200 {
		t.Fatal(string(b))
	}
	var v map[string]any
	json.Unmarshal(b, &v)
	os.Rename(filepath.Join(r.s.root, "Music/a.txt"), filepath.Join(r.s.root, "Music/moved.txt"))
	os.WriteFile(filepath.Join(r.s.root, "Music/a.txt"), []byte("replacement"), 0644)
	data, e := os.ReadFile(v["fd_path"].(string))
	if e != nil || string(data) != "original" {
		t.Fatal("preview changed inode", e)
	}
	if c, _ := r.req(t, false, "POST", "/native/open", map[string]string{"path": "/Music/a.txt"}, ""); c != 404 {
		t.Fatal("LAN accessed native", c)
	}
	r.req(t, true, "POST", "/native/close", map[string]any{"id": v["id"]}, "")
	if _, e := os.ReadFile(v["fd_path"].(string)); e == nil {
		t.Fatal("lease still open")
	}
}
func TestFolderTransferNestedSingleApprovalResumeAndKeepBoth(t *testing.T) {
	r := newRig(t)
	r.login(t)
	os.Mkdir(filepath.Join(r.s.root, "B/Album"), 0755)
	entries := []FolderEntry{{Path: "Disc 1/Bài hát.flac", Size: 11}, {Path: "readme.txt", Size: 4}, {Path: "Empty", Directory: true}}
	c, b := r.req(t, false, "POST", "/api/folders", map[string]any{"name": "Album", "dest": "/A", "entries": entries, "fingerprint": "sample"}, "")
	if c != 200 {
		t.Fatal(string(b))
	}
	var res struct {
		Upload Upload `json:"upload"`
		Ticket string `json:"ticket"`
	}
	json.Unmarshal(b, &res)
	g := res.Upload
	r.s.mu.Lock()
	childCount := len(r.s.uploads)
	r.s.mu.Unlock()
	if childCount != 1 {
		t.Fatal("children created before approval")
	}
	c, b = r.req(t, true, "POST", "/native/receive", map[string]any{"id": g.ID, "accept": true, "dest": "/B"}, "")
	if c != 200 {
		t.Fatal(string(b))
	}
	for i, e := range entries {
		if e.Directory {
			continue
		}
		c, b = r.req(t, false, "POST", "/api/folder-entry", map[string]string{"id": g.ID, "ticket": res.Ticket, "path": e.Path}, "")
		if c != 200 {
			t.Fatal(string(b))
		}
		var child struct {
			Upload Upload `json:"upload"`
			Ticket string `json:"ticket"`
		}
		json.Unmarshal(b, &child)
		payload := bytes.Repeat([]byte{byte('a' + i)}, int(e.Size))
		half := len(payload) / 2
		c, b = r.req(t, false, "PUT", "/api/uploads/"+child.Upload.ID+"?offset=0", payload[:half], child.Ticket)
		if c != 200 {
			t.Fatal(string(b))
		}
		c, b = r.req(t, false, "POST", "/api/folder-entry", map[string]string{"id": g.ID, "ticket": res.Ticket, "path": e.Path}, "")
		if c != 200 {
			t.Fatal(string(b))
		}
		json.Unmarshal(b, &child)
		if child.Upload.Offset != int64(half) {
			t.Fatal("not resumable")
		}
		c, b = r.req(t, false, "PUT", fmt.Sprintf("/api/uploads/%s?offset=%d", child.Upload.ID, half), payload[half:], child.Ticket)
		if c != 200 {
			t.Fatal(string(b))
		}
		c, b = r.req(t, false, "POST", "/api/uploads/"+child.Upload.ID+"?finish=1", map[string]any{}, child.Ticket)
		if c != 200 {
			t.Fatal(string(b))
		}
		r.s.mu.Lock()
		root := r.s.uploads[g.ID].Root
		r.s.mu.Unlock()
		actual, e2 := os.ReadFile(filepath.Join(r.s.root, strings.TrimPrefix(root, "/"), e.Path))
		if e2 != nil || !bytes.Equal(actual, payload) {
			t.Fatal("nested content", e2)
		}
	}
	c, b = r.req(t, false, "POST", "/api/folders/"+g.ID+"?finish=1", map[string]any{}, res.Ticket)
	if c != 200 {
		t.Fatal(string(b))
	}
	r.s.mu.Lock()
	out := *r.s.uploads[g.ID]
	r.s.mu.Unlock()
	if out.State != "done" || out.Offset != 15 || out.Root == "/B/Album" {
		t.Fatal("folder result", out.State, out.Offset, out.Root)
	}
	if st, e := os.Stat(filepath.Join(r.s.root, strings.TrimPrefix(out.Root, "/"), "Empty")); e != nil || !st.IsDir() {
		t.Fatal("empty directory lost")
	}
}
func TestFolderManifestConfinementAndFolderPicker(t *testing.T) {
	r := newRig(t)
	r.login(t)
	for _, entries := range [][]FolderEntry{{{Path: "../escape", Size: 1}}, {{Path: "a", Size: 1}, {Path: "a/child", Size: 1}}, {{Path: "a", Size: 1}, {Path: "A", Size: 2}}} {
		if c, b := r.req(t, false, "POST", "/api/folders", map[string]any{"name": "Folder", "dest": "/A", "entries": entries}, ""); c == 200 {
			t.Fatal("bad manifest accepted", string(b))
		}
	}
	os.WriteFile(filepath.Join(r.s.root, "A/file.txt"), []byte("text"), 0644)
	os.Mkdir(filepath.Join(r.s.root, "A/Sub"), 0755)
	c, b := r.req(t, true, "GET", "/api/list?path=/A&folders=1", nil, "")
	if c != 200 || bytes.Contains(b, []byte("file.txt")) || !bytes.Contains(b, []byte("Sub")) {
		t.Fatal("folder picker listing", string(b))
	}
}
func TestFolderRestartReconcilesChildOffset(t *testing.T) {
	r := newRig(t)
	r.login(t)
	c, b := r.req(t, false, "POST", "/api/folders", map[string]any{"name": "Resume", "dest": "/A", "fingerprint": "restart-folder", "entries": []FolderEntry{{Path: "sub/one.txt", Size: 6}}}, "")
	if c != 200 {
		t.Fatal(string(b))
	}
	var group struct {
		Upload Upload `json:"upload"`
		Ticket string `json:"ticket"`
	}
	json.Unmarshal(b, &group)
	r.req(t, true, "POST", "/native/receive", map[string]any{"id": group.Upload.ID, "accept": true}, "")
	c, b = r.req(t, false, "POST", "/api/folder-entry", map[string]string{"id": group.Upload.ID, "ticket": group.Ticket, "path": "sub/one.txt"}, "")
	if c != 200 {
		t.Fatal(string(b))
	}
	var child struct {
		Upload Upload `json:"upload"`
		Ticket string `json:"ticket"`
	}
	json.Unmarshal(b, &child)
	c, b = r.req(t, false, "PUT", "/api/uploads/"+child.Upload.ID+"?offset=0", []byte("abc"), child.Ticket)
	if c != 200 {
		t.Fatal(string(b))
	}
	s, e := newServer(r.s.root, r.s.data)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { close(s.stop); <-s.jobsDone; s.rootFD.Close() }()
	if s.uploads[group.Upload.ID].Offset != 3 || s.uploads[child.Upload.ID].Offset != 3 || len(s.uploads[group.Upload.ID].Entries) != 1 {
		t.Fatal("folder resume metadata was not preserved")
	}
	if s.uploads[group.Upload.ID].Root != "/A/Resume" {
		t.Fatal("wrong root")
	}
}
