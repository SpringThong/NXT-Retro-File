// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, e := os.ReadFile(filepath.Join("../tests/fixtures", name))
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func queueNative(t *testing.T, r *rig, route string, body any) string {
	t.Helper()
	c, b := r.req(t, true, "POST", route, body, "")
	if c != 200 {
		t.Fatal(route, c, string(b))
	}
	var v map[string]string
	json.Unmarshal(b, &v)
	return v["id"]
}
func TestRAR4RAR5SolidAndCompressedExtraction(t *testing.T) {
	r := newRig(t)
	var expected map[string]map[string]struct {
		Size int    `json:"size"`
		SHA  string `json:"sha256"`
	}
	json.Unmarshal(fixture(t, "rar-reference.json"), &expected)
	for name, files := range expected {
		os.WriteFile(filepath.Join(r.s.root, "Downloads", name), fixture(t, name), 0644)
		p := "/Downloads/" + name
		c, b := r.req(t, true, "GET", "/native/archive/list?path="+p, nil, "")
		if c != 200 || !bytes.Contains(b, []byte(`"format":"RAR"`)) {
			t.Fatal(name, string(b))
		}
		id := queueNative(t, r, "/api/extract", map[string]string{"path": p, "dest": "/A"})
		result := taskResult(t, r, id)
		if result.State != "done" {
			t.Fatal(name, result.Error)
		}
		dest := strings.TrimSuffix(name, path.Ext(name))
		for rel, expected := range files {
			b, e := os.ReadFile(filepath.Join(r.s.root, "A", dest, rel))
			if e != nil {
				t.Fatal(e)
			}
			hash := sha256.Sum256(b)
			if len(b) != expected.Size || hex.EncodeToString(hash[:]) != expected.SHA {
				t.Fatal("independent decoder mismatch", name, rel)
			}
		}
	}
}
func TestRARTraversalSymlinksAndEncryptionDoNotCommit(t *testing.T) {
	r := newRig(t)
	for _, name := range []string{"unsafe-rar4.rar", "test_read_format_rar.rar", "test_read_format_rar5_solid_encrypted.rar"} {
		os.WriteFile(filepath.Join(r.s.root, "Downloads", name), fixture(t, name), 0644)
		id := queueNative(t, r, "/api/extract", map[string]string{"path": "/Downloads/" + name, "dest": "/A"})
		if result := taskResult(t, r, id); result.State != "error" {
			t.Fatal(name, "unsafe extraction succeeded")
		}
		if r.s.exists("/A/" + strings.TrimSuffix(name, ".rar")) {
			t.Fatal("committed unsafe archive", name)
		}
	}
	if r.s.exists("/outside.txt") {
		t.Fatal("archive escaped destination")
	}
}
func TestPermanentDeleteRequiresLocalConfirmationAndProtectsSystem(t *testing.T) {
	r := newRig(t)
	r.login(t)
	os.WriteFile(filepath.Join(r.s.root, "A/keep.txt"), []byte("keep"), 0644)
	if c, _ := r.req(t, true, "POST", "/native/delete", map[string]any{"paths": []string{"/A/keep.txt"}}, ""); c == 200 {
		t.Fatal("deleted without confirmation")
	}
	if !r.s.exists("/A/keep.txt") {
		t.Fatal("unconfirmed delete changed file")
	}
	for _, p := range []string{"/", "/Tools", "/Tools/NXT Retro File.pak", "/.nxtfile", "/../escape"} {
		if c, b := r.req(t, true, "POST", "/native/delete", map[string]any{"paths": []string{p}, "confirm": true}, ""); c == 200 {
			t.Fatal("protected delete accepted", p, string(b))
		}
	}
	if c, _ := r.req(t, false, "POST", "/native/delete", map[string]any{"paths": []string{"/A/keep.txt"}, "confirm": true}, ""); c != 404 {
		t.Fatal("LAN got permanent deletion", c)
	}
	os.MkdirAll(filepath.Join(r.s.root, "B/sub"), 0755)
	os.WriteFile(filepath.Join(r.s.root, "B/sub/delete.txt"), []byte("delete"), 0644)
	external := filepath.Join(t.TempDir(), "outside.txt")
	os.WriteFile(external, []byte("outside"), 0644)
	os.Symlink(external, filepath.Join(r.s.root, "B/sub/link"))
	id := queueNative(t, r, "/native/delete", map[string]any{"paths": []string{"/B/sub"}, "confirm": true})
	if result := taskResult(t, r, id); result.State != "done" {
		t.Fatal(result.Error)
	}
	if r.s.exists("/B/sub") || !r.s.exists("/A/keep.txt") {
		t.Fatal("wrong deletion scope")
	}
	if b, e := os.ReadFile(external); e != nil || string(b) != "outside" {
		t.Fatal("followed deletion symlink")
	}
}
func TestTrashQueueSinglePurgeAndEmptyTrash(t *testing.T) {
	r := newRig(t)
	for _, name := range []string{"one.txt", "two.txt", "three.txt"} {
		os.WriteFile(filepath.Join(r.s.root, "A", name), []byte(name), 0644)
	}
	id := queueNative(t, r, "/native/trash", map[string]any{"paths": []string{"/A/one.txt", "/A/two.txt", "/A/three.txt"}})
	if result := taskResult(t, r, id); result.State != "done" {
		t.Fatal(result.Error)
	}
	r.s.mu.Lock()
	records := append([]Trash{}, r.s.trash...)
	r.s.mu.Unlock()
	if len(records) != 3 {
		t.Fatal("trash count")
	}
	id = queueNative(t, r, "/native/trash/purge", map[string]any{"ids": []string{records[0].ID}, "confirm": true})
	if result := taskResult(t, r, id); result.State != "done" {
		t.Fatal(result.Error)
	}
	r.s.mu.Lock()
	count := len(r.s.trash)
	r.s.mu.Unlock()
	if count != 2 {
		t.Fatal("single purge affected wrong records")
	}
	if r.s.exists("/.nxtfile/trash/" + records[0].ID) {
		t.Fatal("payload not removed")
	}
	id = queueNative(t, r, "/native/trash/purge", map[string]any{"all": true, "confirm": true})
	if result := taskResult(t, r, id); result.State != "done" {
		t.Fatal(result.Error)
	}
	r.s.mu.Lock()
	count = len(r.s.trash)
	r.s.mu.Unlock()
	if count != 0 {
		t.Fatal("trash not empty")
	}
	entries, e := os.ReadDir(filepath.Join(r.s.root, ".nxtfile/trash"))
	if e != nil || len(entries) != 0 {
		t.Fatal("trash payload left behind", e)
	}
}
