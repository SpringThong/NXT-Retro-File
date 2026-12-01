// SPDX-License-Identifier: MIT
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type rig struct {
	s           *Server
	native, lan *httptest.Server
	client      *http.Client
	cookie      *http.Cookie
}

func newRig(t *testing.T) *rig {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"Music", "Movies", "Books", "Downloads", "A", "B", "Tools/NXT Retro File.pak/data"} {
		if e := os.MkdirAll(filepath.Join(root, d), 0755); e != nil {
			t.Fatal(e)
		}
	}
	s, e := newServer(root, filepath.Join(root, "Tools/NXT Retro File.pak/data"))
	if e != nil {
		t.Fatal(e)
	}
	r := &rig{s: s, native: httptest.NewServer(s.middleware(true)), lan: httptest.NewServer(s.middleware(false)), client: &http.Client{Timeout: 5 * time.Second}}
	t.Cleanup(func() {
		r.native.Close()
		r.lan.Close()
		close(s.stop)
		<-s.jobsDone
		s.rootFD.Close()
	})
	return r
}
func (r *rig) req(t *testing.T, native bool, method, p string, body any, ticket string) (int, []byte) {
	t.Helper()
	var data io.Reader
	if body != nil {
		if b, ok := body.([]byte); ok {
			data = bytes.NewReader(b)
		} else {
			v, _ := json.Marshal(body)
			data = bytes.NewReader(v)
		}
	}
	base := r.lan.URL
	if native {
		base = r.native.URL
	}
	q, _ := http.NewRequest(method, base+p, data)
	if native {
		q.Header.Set("X-NXT-Token", r.s.token)
	} else {
		q.Header.Set("X-NXT-Request", "1")
		if r.cookie != nil {
			q.AddCookie(r.cookie)
		}
	}
	if ticket != "" {
		q.Header.Set("X-NXT-Upload", ticket)
	}
	res, e := r.client.Do(q)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if p == "/auth" && res.StatusCode == 200 {
		r.cookie = res.Cookies()[0]
	}
	return res.StatusCode, b
}
func (r *rig) login(t *testing.T) {
	r.req(t, true, "POST", "/native/share", map[string]any{"enabled": true}, "")
	if c, b := r.req(t, false, "POST", "/auth", map[string]string{"pin": r.s.pin}, ""); c != 200 {
		t.Fatal(c, string(b))
	}
}
func TestAuthConfinementAndRepeatRootList(t *testing.T) {
	r := newRig(t)
	os.WriteFile(filepath.Join(r.s.root, "Music/a.flac"), []byte("audio"), 0644)
	if c, _ := r.req(t, false, "GET", "/api/list?path=/", nil, ""); c != 403 {
		t.Fatal("LAN must start disabled")
	}
	r.login(t)
	for i := 0; i < 3; i++ {
		c, b := r.req(t, true, "GET", "/api/list?path=/", nil, "")
		if c != 200 || !bytes.Contains(b, []byte("Music")) {
			t.Fatal("repeated root listing failed", string(b))
		}
	}
	for _, p := range []string{"/../etc/passwd", "/.nxtfile/staging", "/tools/nxt retro file.pak/data/worker.ready"} {
		c, _ := r.req(t, false, "GET", "/api/list?path="+url.QueryEscape(p), nil, "")
		if c == 200 {
			t.Fatal("escaped protected root", p)
		}
	}
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret"), []byte("hidden"), 0644)
	os.Symlink(outside, filepath.Join(r.s.root, "link"))
	if c, _ := r.req(t, false, "GET", "/api/download?path=/link/secret", nil, ""); c == 200 {
		t.Fatal("followed symlink")
	}
	if c, _ := r.req(t, false, "POST", "/api/rename", map[string]string{"path": "/Music/a.flac", "name": "../bad"}, ""); c == 200 {
		t.Fatal("accepted traversal name")
	}
}
func TestUploadAcceptResumeKeepBothAndHash(t *testing.T) {
	r := newRig(t)
	r.login(t)
	payload := bytes.Repeat([]byte("NXT-0123456789-"), 40000)
	os.WriteFile(filepath.Join(r.s.root, "Books/book.epub"), []byte("original"), 0644)
	c, b := r.req(t, false, "POST", "/api/uploads", map[string]any{"name": "book.epub", "dest": "/Books", "size": len(payload), "fingerprint": "book"}, "")
	if c != 200 {
		t.Fatal(string(b))
	}
	var result struct {
		Upload Upload `json:"upload"`
		Ticket string `json:"ticket"`
	}
	json.Unmarshal(b, &result)
	id, ticket := result.Upload.ID, result.Ticket
	if _, e := os.Stat(filepath.Join(r.s.root, "Books/book (2).epub")); !os.IsNotExist(e) {
		t.Fatal("wrote before approval")
	}
	if c, _ := r.req(t, false, "PUT", "/api/uploads/"+id+"?offset=0", payload[:1000], ticket); c != 409 {
		t.Fatal("wrote pending upload")
	}
	if c, b := r.req(t, true, "POST", "/native/receive", map[string]any{"id": id, "accept": true}, ""); c != 200 {
		t.Fatal(string(b))
	}
	for _, chunk := range []struct{ off, n int }{{0, 123456}, {123456, len(payload) - 123456}} {
		c, b = r.req(t, false, "PUT", fmt.Sprintf("/api/uploads/%s?offset=%d", id, chunk.off), payload[chunk.off:chunk.off+chunk.n], ticket)
		if c != 200 {
			t.Fatal(c, string(b))
		}
	}
	if c, _ := r.req(t, false, "PUT", "/api/uploads/"+id+"?offset=0", payload[:10], ticket); c != 409 {
		t.Fatal("accepted stale offset")
	}
	c, b = r.req(t, false, "POST", "/api/uploads/"+id+"?finish=1&sha256=1", map[string]string{}, ticket)
	if c != 200 {
		t.Fatal(c, string(b))
	}
	var u Upload
	json.Unmarshal(b, &u)
	if u.Conflict == nil {
		t.Fatal("missing collision prompt")
	}
	chooseConflict(t, r, *u.Conflict, "keep", false)
	c, b = r.req(t, false, "POST", "/api/uploads/"+id+"?finish=1&sha256=1", map[string]string{}, ticket)
	if c != 200 {
		t.Fatal(c, string(b))
	}
	json.Unmarshal(b, &u)
	hash := sha256.Sum256(payload)
	if u.SHA256 != hex.EncodeToString(hash[:]) {
		t.Fatal("SHA mismatch")
	}
	got, e := os.ReadFile(filepath.Join(r.s.root, "Books/book (2).epub"))
	if e != nil || !bytes.Equal(got, payload) {
		t.Fatal("received bytes mismatch", e)
	}
	old, _ := os.ReadFile(filepath.Join(r.s.root, "Books/book.epub"))
	if string(old) != "original" {
		t.Fatal("overwrote original")
	}
	if r.s.disk().Available != r.s.disk().Free {
		t.Fatal("reservation not released")
	}
}
func waitTask(t *testing.T, s *Server, id string) *Task {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		for _, p := range s.tasks {
			if p.ID == id && (p.State == "done" || p.State == "error" || p.State == "canceled") {
				copy := *p
				s.mu.Unlock()
				return &copy
			}
		}
		s.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("task timeout")
	return nil
}
func TestCopyMoveTrashRestoreAndPagination(t *testing.T) {
	r := newRig(t)
	for i := 0; i < 180; i++ {
		os.WriteFile(filepath.Join(r.s.root, fmt.Sprintf("A/track-%03d.flac", i)), []byte("music"), 0644)
	}
	c, b := r.req(t, true, "GET", "/api/list?path=/A&offset=128", nil, "")
	var ls struct {
		Total   int
		Entries []Entry
	}
	json.Unmarshal(b, &ls)
	if c != 200 || ls.Total != 180 || len(ls.Entries) != 52 {
		t.Fatal("pagination", string(b))
	}
	for _, move := range []bool{false, true} {
		c, b = r.req(t, true, "POST", "/api/copy", map[string]any{"paths": []string{"/A/track-000.flac"}, "dest": "/B", "move": move}, "")
		if c != 200 {
			t.Fatal(string(b))
		}
		var v map[string]string
		json.Unmarshal(b, &v)
		if move {
			chooseConflict(t, r, nextConflict(t, r), "keep", false)
		}
		task := waitTask(t, r.s, v["id"])
		if task.State != "done" {
			t.Fatal(task.Error)
		}
	}
	for _, n := range []string{"track-000.flac", "track-000 (2).flac"} {
		if b, e := os.ReadFile(filepath.Join(r.s.root, "B", n)); e != nil || string(b) != "music" {
			t.Fatal(n, e)
		}
	}
	if c, b = r.req(t, true, "POST", "/api/trash", map[string]any{"paths": []string{"/B/track-000.flac"}}, ""); c != 200 {
		t.Fatal(string(b))
	}
	if _, e := os.Stat(filepath.Join(r.s.root, "B/track-000.flac")); !os.IsNotExist(e) {
		t.Fatal("trash did not move")
	}
	r.s.mu.Lock()
	id := r.s.trash[0].ID
	r.s.mu.Unlock()
	if c, b = r.req(t, true, "POST", "/api/restore", map[string]string{"id": id}, ""); c != 200 {
		t.Fatal(string(b))
	}
	if _, e := os.Stat(filepath.Join(r.s.root, "B/track-000.flac")); e != nil {
		t.Fatal("restore failed")
	}
}
func TestZIPTraversalAndPartialCleanup(t *testing.T) {
	r := newRig(t)
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	f, _ := z.Create("../escape.txt")
	f.Write([]byte("bad"))
	z.Close()
	os.WriteFile(filepath.Join(r.s.root, "A/bad.zip"), buf.Bytes(), 0644)
	c, b := r.req(t, true, "POST", "/api/extract", map[string]string{"path": "/A/bad.zip", "dest": "/B"}, "")
	if c != 200 {
		t.Fatal(string(b))
	}
	var out map[string]string
	json.Unmarshal(b, &out)
	task := waitTask(t, r.s, out["id"])
	if task.State != "error" {
		t.Fatal("unsafe zip accepted")
	}
	if _, e := os.Stat(filepath.Join(r.s.root, "escape.txt")); !os.IsNotExist(e) {
		t.Fatal("zip escaped")
	}
	buf.Reset()
	z = zip.NewWriter(&buf)
	f, _ = z.Create("folder/hello.txt")
	f.Write([]byte("hello"))
	z.Close()
	os.WriteFile(filepath.Join(r.s.root, "A/valid.zip"), buf.Bytes(), 0644)
	_, b = r.req(t, true, "POST", "/api/extract", map[string]string{"path": "/A/valid.zip", "dest": "/B"}, "")
	json.Unmarshal(b, &out)
	task = waitTask(t, r.s, out["id"])
	if task.State != "done" {
		t.Fatal(task.Error)
	}
	got, e := os.ReadFile(filepath.Join(r.s.root, "B/valid/folder/hello.txt"))
	if e != nil || string(got) != "hello" {
		t.Fatal("valid zip extraction", e)
	}
}
func TestAuthCookieAndCSRF(t *testing.T) {
	r := newRig(t)
	r.login(t)
	q, _ := http.NewRequest("POST", r.lan.URL+"/api/mkdir", strings.NewReader(`{"path":"/","name":"bad"}`))
	q.AddCookie(r.cookie)
	q.Header.Set("Origin", "http://evil.invalid")
	q.Header.Set("X-NXT-Request", "1")
	res, e := r.client.Do(q)
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatal("cross-origin request allowed")
	}
	q, _ = http.NewRequest("GET", r.native.URL+"/native/state", nil)
	res, e = r.client.Do(q)
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatal("native endpoint missing token gate")
	}
}

func TestUploadPauseResumeAndSpacePreflight(t *testing.T) {
	r := newRig(t)
	r.login(t)
	c, b := r.req(t, false, "POST", "/api/uploads", map[string]any{"name": "large.bin", "dest": "/Downloads", "size": int64(r.s.disk().Free) + 1, "fingerprint": "large"}, "")
	if c != 200 {
		t.Fatal(string(b))
	}
	var v struct {
		Upload Upload `json:"upload"`
		Ticket string `json:"ticket"`
	}
	json.Unmarshal(b, &v)
	if c, _ := r.req(t, true, "POST", "/native/receive", map[string]any{"id": v.Upload.ID, "accept": true}, ""); c == 200 {
		t.Fatal("overcommitted disk space")
	}
	payload := []byte("first halfsecond half")
	_, b = r.req(t, false, "POST", "/api/uploads", map[string]any{"name": "resumed.bin", "dest": "/Downloads", "size": len(payload), "fingerprint": "resume"}, "")
	json.Unmarshal(b, &v)
	id, ticket := v.Upload.ID, v.Ticket
	r.req(t, true, "POST", "/native/receive", map[string]any{"id": id, "accept": true}, "")
	r.req(t, false, "PUT", "/api/uploads/"+id+"?offset=0", payload[:10], ticket)
	r.req(t, true, "POST", "/native/receive", map[string]any{"id": id, "accept": false}, "")
	if c, _ := r.req(t, false, "PUT", "/api/uploads/"+id+"?offset=10", payload[10:], ticket); c != 409 {
		t.Fatal("wrote while paused")
	}
	if c, b := r.req(t, true, "POST", "/native/receive", map[string]any{"id": id, "accept": true}, ""); c != 200 {
		t.Fatal("resume failed", string(b))
	}
	if c, b := r.req(t, false, "PUT", "/api/uploads/"+id+"?offset=10", payload[10:], ticket); c != 200 {
		t.Fatal(string(b))
	}
	if c, b := r.req(t, false, "POST", "/api/uploads/"+id+"?finish=1", map[string]any{}, ticket); c != 200 {
		t.Fatal(string(b))
	}
	got, _ := os.ReadFile(filepath.Join(r.s.root, "Downloads/resumed.bin"))
	if !bytes.Equal(got, payload) {
		t.Fatal("resume changed bytes")
	}
}
func TestDownloadRange(t *testing.T) {
	r := newRig(t)
	r.login(t)
	os.WriteFile(filepath.Join(r.s.root, "Books/range.txt"), []byte("0123456789"), 0644)
	q, _ := http.NewRequest("GET", r.lan.URL+"/api/download?path=/Books/range.txt", nil)
	q.AddCookie(r.cookie)
	q.Header.Set("Range", "bytes=3-6")
	res, e := r.client.Do(q)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	got, _ := io.ReadAll(res.Body)
	if res.StatusCode != 206 || string(got) != "3456" {
		t.Fatal("range transfer", res.StatusCode, string(got))
	}
}
func TestFATFallbackPreservesExistingTargets(t *testing.T) {
	r := newRig(t)
	d, e := r.s.openDir("/A")
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	os.WriteFile(filepath.Join(r.s.root, "A/source"), []byte("source"), 0644)
	os.WriteFile(filepath.Join(r.s.root, "A/existing"), []byte("original"), 0644)
	if e = reserveAndRename(d, "source", d, "existing"); e == nil {
		t.Fatal("fallback overwrote existing target")
	}
	if e = reserveAndRename(d, "source", d, "renamed"); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(filepath.Join(r.s.root, "A/renamed"))
	if string(b) != "source" {
		t.Fatal("fallback data mismatch")
	}
	os.Mkdir(filepath.Join(r.s.root, "A/dir"), 0755)
	os.WriteFile(filepath.Join(r.s.root, "A/dir/file"), []byte("ok"), 0644)
	if e = reserveAndRename(d, "dir", d, "renamed-dir"); e != nil {
		t.Fatal("directory fallback", e)
	}
	b, _ = os.ReadFile(filepath.Join(r.s.root, "A/renamed-dir/file"))
	if string(b) != "ok" {
		t.Fatal("directory fallback lost content")
	}
}
