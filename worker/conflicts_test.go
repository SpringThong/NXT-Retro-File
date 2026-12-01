// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func nextConflict(t *testing.T, r *rig) FileConflict {
	t.Helper()
	for i := 0; i < 300; i++ {
		_, b := r.req(t, true, "GET", "/native/state", nil, "")
		var out struct{ Conflict *FileConflict }
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		if out.Conflict != nil {
			return *out.Conflict
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no conflict prompt")
	return FileConflict{}
}

func chooseConflict(t *testing.T, r *rig, c FileConflict, choice string, all bool) {
	t.Helper()
	if code, body := r.req(t, true, "POST", "/native/conflict", map[string]any{"id": c.ID, "choice": choice, "all": all}, ""); code != 200 {
		t.Fatal(code, string(body))
	}
}

func queueTestCopy(t *testing.T, r *rig, paths []string, dest string, move bool) string {
	t.Helper()
	code, body := r.req(t, true, "POST", "/api/copy", map[string]any{"paths": paths, "dest": dest, "move": move}, "")
	var out map[string]string
	if code != 200 || json.Unmarshal(body, &out) != nil {
		t.Fatal(code, string(body))
	}
	return out["id"]
}

func assertBytes(t *testing.T, p string, expected []byte) {
	t.Helper()
	got, err := os.ReadFile(p)
	if err != nil || !bytes.Equal(got, expected) {
		t.Fatalf("%s: %q, %v", p, got, err)
	}
}

func TestDesktopCopyMoveConflictChoices(t *testing.T) {
	for _, move := range []bool{false, true} {
		for _, choice := range []string{"overwrite", "keep", "skip", "cancel"} {
			t.Run(choice+map[bool]string{false: "-copy", true: "-move"}[move], func(t *testing.T) {
				r := newRig(t)
				source := filepath.Join(r.s.root, "A/launch.sh")
				dest := filepath.Join(r.s.root, "B/launch.sh")
				os.WriteFile(source, []byte("new patch"), 0644)
				os.WriteFile(dest, []byte("working old"), 0755)
				id := queueTestCopy(t, r, []string{"/A/launch.sh"}, "/B", move)
				c := nextConflict(t, r)
				if c.Dest != "/B/launch.sh" || !c.CanOverwrite {
					t.Fatal(c)
				}
				assertBytes(t, dest, []byte("working old"))
				if code, _ := r.req(t, false, "POST", "/native/conflict", map[string]any{"id": c.ID, "choice": "overwrite"}, ""); code == 200 {
					t.Fatal("LAN authorized overwrite")
				}
				chooseConflict(t, r, c, choice, false)
				job := waitTask(t, r.s, id)
				if choice == "cancel" {
					if job.State != "canceled" {
						t.Fatal(job)
					}
				} else if job.State != "done" {
					t.Fatal(job)
				}
				if choice == "overwrite" {
					assertBytes(t, dest, []byte("new patch"))
					info, _ := os.Stat(dest)
					if info.Mode().Perm() != 0755 {
						t.Fatal("lost executable permissions", info.Mode())
					}
				} else {
					assertBytes(t, dest, []byte("working old"))
				}
				if choice == "keep" {
					assertBytes(t, filepath.Join(r.s.root, "B/launch (2).sh"), []byte("new patch"))
				}
				if !move || choice == "skip" || choice == "cancel" {
					assertBytes(t, source, []byte("new patch"))
				} else if _, err := os.Stat(source); !os.IsNotExist(err) {
					t.Fatal("move source remains", err)
				}
				if c2 := r.s.firstConflictForTest(); c2 != nil {
					t.Fatal("terminal conflict still visible", c2)
				}
			})
		}
	}
}

func (s *Server) firstConflictForTest() *FileConflict {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.firstConflictLocked()
}

func TestDesktopFolderPatchMergesAndApplyAllIsScoped(t *testing.T) {
	r := newRig(t)
	for _, dir := range []string{"A/Tools/Target/sub", "Tools/Target/sub", "Tools/Target/data", "Tools/NXT_Retro_File"} {
		os.MkdirAll(filepath.Join(r.s.root, dir), 0755)
	}
	for _, name := range []string{"a.elf", "b.elf", "sub/c.txt"} {
		os.WriteFile(filepath.Join(r.s.root, "A/Tools/Target", name), []byte("new "+name), 0644)
		os.WriteFile(filepath.Join(r.s.root, "Tools/Target", name), []byte("old "+name), 0755)
	}
	os.WriteFile(filepath.Join(r.s.root, "Tools/Target/data/my-settings.json"), []byte("keep settings"), 0600)
	os.WriteFile(filepath.Join(r.s.root, "Tools/Target/untouched.txt"), []byte("keep unrelated"), 0644)
	id := queueTestCopy(t, r, []string{"/A/Tools"}, "/", false)
	chooseConflict(t, r, nextConflict(t, r), "overwrite", true)
	if job := waitTask(t, r.s, id); job.State != "done" {
		t.Fatal(job)
	}
	for _, name := range []string{"a.elf", "b.elf", "sub/c.txt"} {
		assertBytes(t, filepath.Join(r.s.root, "Tools/Target", name), []byte("new "+name))
	}
	assertBytes(t, filepath.Join(r.s.root, "Tools/Target/data/my-settings.json"), []byte("keep settings"))
	assertBytes(t, filepath.Join(r.s.root, "Tools/Target/untouched.txt"), []byte("keep unrelated"))
	if _, err := os.Stat(filepath.Join(r.s.root, "Tools (2)")); !os.IsNotExist(err) {
		t.Fatal("folder was duplicated")
	}
	// A later operation must ask again; apply-all never becomes a global default.
	id = queueTestCopy(t, r, []string{"/A/Tools/Target/a.elf"}, "/Tools/Target", false)
	chooseConflict(t, r, nextConflict(t, r), "skip", false)
	if job := waitTask(t, r.s, id); job.State != "done" || job.Skipped != 1 {
		t.Fatal(job)
	}
}

func TestDesktopMoveMergeSkipLeavesSourceAndDestinationData(t *testing.T) {
	r := newRig(t)
	for _, dir := range []string{"A/Patch", "B/Patch"} {
		os.MkdirAll(filepath.Join(r.s.root, dir), 0755)
	}
	os.WriteFile(filepath.Join(r.s.root, "A/Patch/a.txt"), []byte("incoming"), 0644)
	os.WriteFile(filepath.Join(r.s.root, "A/Patch/new.txt"), []byte("new"), 0644)
	os.WriteFile(filepath.Join(r.s.root, "B/Patch/a.txt"), []byte("old"), 0644)
	id := queueTestCopy(t, r, []string{"/A/Patch"}, "/B", true)
	chooseConflict(t, r, nextConflict(t, r), "skip", true)
	if job := waitTask(t, r.s, id); job.State != "done" {
		t.Fatal(job)
	}
	assertBytes(t, filepath.Join(r.s.root, "A/Patch/a.txt"), []byte("incoming"))
	assertBytes(t, filepath.Join(r.s.root, "B/Patch/a.txt"), []byte("old"))
	assertBytes(t, filepath.Join(r.s.root, "B/Patch/new.txt"), []byte("new"))
}

func TestDesktopFileDirectoryAndSelfProtection(t *testing.T) {
	r := newRig(t)
	os.WriteFile(filepath.Join(r.s.root, "A/item"), []byte("incoming"), 0644)
	os.MkdirAll(filepath.Join(r.s.root, "B/item"), 0755)
	os.WriteFile(filepath.Join(r.s.root, "B/item/precious.txt"), []byte("keep"), 0644)
	id := queueTestCopy(t, r, []string{"/A/item"}, "/B", false)
	c := nextConflict(t, r)
	if c.CanOverwrite {
		t.Fatal("directory overwrite allowed")
	}
	if code, _ := r.req(t, true, "POST", "/native/conflict", map[string]any{"id": c.ID, "choice": "overwrite", "all": true}, ""); code == 200 {
		t.Fatal("directory replaced")
	}
	chooseConflict(t, r, c, "keep", false)
	if job := waitTask(t, r.s, id); job.State != "done" {
		t.Fatal(job)
	}
	assertBytes(t, filepath.Join(r.s.root, "B/item/precious.txt"), []byte("keep"))
	assertBytes(t, filepath.Join(r.s.root, "B/item (2)"), []byte("incoming"))
	if code, _ := r.req(t, true, "POST", "/api/copy", map[string]any{"paths": []string{"/A/item"}, "dest": "/Tools/NXT Retro File.pak"}, ""); code == 200 {
		t.Fatal("running file manager allowed patch")
	}
}

func TestUploadDesktopOverwriteKeepSkipAndChangedDestination(t *testing.T) {
	for _, choice := range []string{"overwrite", "keep", "skip", "cancel", "changed"} {
		t.Run(choice, func(t *testing.T) {
			r := newRig(t)
			r.login(t)
			dest := filepath.Join(r.s.root, "Downloads/launch.sh")
			os.WriteFile(dest, []byte("old"), 0755)
			u, ticket := uploadForControls(t, r, "launch.sh", 3)
			r.req(t, true, "POST", "/native/receive", map[string]any{"id": u.ID, "accept": true}, "")
			if c, b := r.req(t, false, "PUT", "/api/uploads/"+u.ID+"?offset=0", []byte("new"), ticket); c != 200 {
				t.Fatal(c, string(b))
			}
			finish := func() Upload {
				c, b := r.req(t, false, "POST", "/api/uploads/"+u.ID+"?finish=1", map[string]any{}, ticket)
				var result Upload
				if c != 200 || json.Unmarshal(b, &result) != nil {
					t.Fatal(c, string(b))
				}
				return result
			}
			v := finish()
			if v.Conflict == nil || v.Conflict.Resolved {
				t.Fatal("did not ask", v)
			}
			assertBytes(t, dest, []byte("old"))
			if choice == "changed" {
				chooseConflict(t, r, *v.Conflict, "overwrite", false)
				os.WriteFile(dest, []byte("changed after prompt"), 0755)
				next := finish()
				if next.Conflict == nil || next.Conflict.ID == v.Conflict.ID || next.Conflict.Resolved {
					t.Fatal("stale overwrite reused", next)
				}
				assertBytes(t, dest, []byte("changed after prompt"))
				chooseConflict(t, r, *next.Conflict, "cancel", false)
				return
			}
			chooseConflict(t, r, *v.Conflict, choice, false)
			if choice == "cancel" {
				assertBytes(t, dest, []byte("old"))
				assertTransferGone(t, r, u.ID)
				return
			}
			v = finish()
			if choice == "skip" {
				if v.State != "skipped" {
					t.Fatal(v)
				}
			} else if v.State != "done" {
				t.Fatal(v)
			}
			if choice == "overwrite" {
				assertBytes(t, dest, []byte("new"))
				info, _ := os.Stat(dest)
				if info.Mode().Perm() != 0755 {
					t.Fatal("lost executable permission")
				}
			} else {
				assertBytes(t, dest, []byte("old"))
			}
			if choice == "keep" {
				assertBytes(t, filepath.Join(r.s.root, "Downloads/launch (2).sh"), []byte("new"))
			}
		})
	}
}

func TestIncomingFolderMergeApplyAllAndSkippedCompletion(t *testing.T) {
	for _, choice := range []string{"overwrite", "keep", "skip"} {
		t.Run(choice, func(t *testing.T) {
			r := newRig(t)
			r.login(t)
			os.MkdirAll(filepath.Join(r.s.root, "B/Patch/sub"), 0755)
			os.WriteFile(filepath.Join(r.s.root, "B/Patch/data.json"), []byte("keep data"), 0600)
			for _, name := range []string{"launch.sh", "sub/app.elf"} {
				os.WriteFile(filepath.Join(r.s.root, "B/Patch", name), []byte("old"), 0755)
			}
			code, body := r.req(t, false, "POST", "/api/folders", map[string]any{"name": "Patch", "dest": "/B", "entries": []FolderEntry{{Path: "launch.sh", Size: 3}, {Path: "sub/app.elf", Size: 3}}, "fingerprint": "patch-folder"}, "")
			var group struct {
				Upload Upload
				Ticket string
			}
			if code != 200 || json.Unmarshal(body, &group) != nil {
				t.Fatal(code, string(body))
			}
			if code, body = r.req(t, true, "POST", "/native/receive", map[string]any{"id": group.Upload.ID, "accept": true}, ""); code != 200 {
				t.Fatal(code, string(body))
			}
			for i, name := range []string{"launch.sh", "sub/app.elf"} {
				code, body = r.req(t, false, "POST", "/api/folder-entry", map[string]string{"id": group.Upload.ID, "ticket": group.Ticket, "path": name}, "")
				var child struct {
					Upload Upload
					Ticket string
				}
				if code != 200 || json.Unmarshal(body, &child) != nil {
					t.Fatal(code, string(body))
				}
				if code, body = r.req(t, false, "PUT", "/api/uploads/"+child.Upload.ID+"?offset=0", []byte("new"), child.Ticket); code != 200 {
					t.Fatal(code, string(body))
				}
				code, body = r.req(t, false, "POST", "/api/uploads/"+child.Upload.ID+"?finish=1", map[string]any{}, child.Ticket)
				var out Upload
				if code != 200 || json.Unmarshal(body, &out) != nil {
					t.Fatal(code, string(body))
				}
				if i == 0 {
					if out.Conflict == nil {
						t.Fatal("missing initial conflict")
					}
					chooseConflict(t, r, *out.Conflict, choice, true)
					code, body = r.req(t, false, "POST", "/api/uploads/"+child.Upload.ID+"?finish=1", map[string]any{}, child.Ticket)
					out = Upload{}
					if code != 200 || json.Unmarshal(body, &out) != nil {
						t.Fatal(code, string(body))
					}
				}
				if out.Conflict != nil || (out.State != "done" && out.State != "skipped") {
					t.Fatal("apply all not used", out)
				}
				want := []byte("old")
				if choice == "overwrite" {
					want = []byte("new")
				}
				assertBytes(t, filepath.Join(r.s.root, "B/Patch", name), want)
			}
			code, body = r.req(t, false, "POST", "/api/folders/"+group.Upload.ID+"?finish=1", map[string]any{}, group.Ticket)
			if code != 200 {
				t.Fatal(code, string(body))
			}
			assertBytes(t, filepath.Join(r.s.root, "B/Patch/data.json"), []byte("keep data"))
			if _, e := os.Stat(filepath.Join(r.s.root, "B/Patch (2)")); !os.IsNotExist(e) {
				t.Fatal("folder duplicated")
			}
		})
	}
}

func TestUploadApplyAllBatchAndClientIsolation(t *testing.T) {
	r := newRig(t)
	r.login(t)
	send := func(name, batch string) Upload {
		os.WriteFile(filepath.Join(r.s.root, "Downloads", name), []byte("old"), 0644)
		code, body := r.req(t, false, "POST", "/api/uploads", map[string]any{"name": name, "size": 3, "dest": "/Downloads", "batch_id": batch}, "")
		var begin struct {
			Upload Upload
			Ticket string
		}
		if code != 200 || json.Unmarshal(body, &begin) != nil {
			t.Fatal(code, string(body))
		}
		r.req(t, true, "POST", "/native/receive", map[string]any{"id": begin.Upload.ID, "accept": true}, "")
		r.req(t, false, "PUT", "/api/uploads/"+begin.Upload.ID+"?offset=0", []byte("new"), begin.Ticket)
		code, body = r.req(t, false, "POST", "/api/uploads/"+begin.Upload.ID+"?finish=1", map[string]any{}, begin.Ticket)
		var out Upload
		if code != 200 || json.Unmarshal(body, &out) != nil {
			t.Fatal(code, string(body))
		}
		return out
	}
	first := send("one.bin", "same-batch")
	if first.Conflict == nil {
		t.Fatal("missing conflict")
	}
	chooseConflict(t, r, *first.Conflict, "overwrite", true)
	second := send("two.bin", "same-batch")
	if second.State != "done" || second.Conflict != nil {
		t.Fatal("batch policy missing", second)
	}
	assertBytes(t, filepath.Join(r.s.root, "Downloads/two.bin"), []byte("new"))
	third := send("three.bin", "different-batch")
	if third.Conflict == nil {
		t.Fatal("policy leaked to new batch")
	}
	chooseConflict(t, r, *third.Conflict, "cancel", false)
	// Reusing the same public batch id from another authenticated browser is insufficient.
	r.login(t)
	fourth := send("four.bin", "same-batch")
	if fourth.Conflict == nil {
		t.Fatal("policy leaked to another session")
	}
	chooseConflict(t, r, *fourth.Conflict, "cancel", false)
}

func TestCancelCopyMoveAfterStagingPreservesOldFile(t *testing.T) {
	for _, move := range []bool{false, true} {
		t.Run(map[bool]string{false: "copy", true: "move"}[move], func(t *testing.T) {
			r := newRig(t)
			old := []byte("working application")
			source := []byte("complete incoming patch")
			os.WriteFile(filepath.Join(r.s.root, "A/app.elf"), source, 0644)
			os.WriteFile(filepath.Join(r.s.root, "B/app.elf"), old, 0755)
			entered, release := make(chan struct{}), make(chan struct{})
			defer func() {
				select {
				case <-release:
				default:
					close(release)
				}
			}()
			r.s.beforeFileCommit = func(dest string) {
				if dest == "/B/app.elf" {
					close(entered)
					<-release
				}
			}
			id := queueTestCopy(t, r, []string{"/A/app.elf"}, "/B", move)
			chooseConflict(t, r, nextConflict(t, r), "overwrite", false)
			select {
			case <-entered:
			case <-time.After(3 * time.Second):
				close(release)
				t.Fatal("copy did not reach commit")
			}
			assertBytes(t, filepath.Join(r.s.root, "B/app.elf"), old)
			code, body := r.req(t, true, "POST", "/api/task", map[string]string{"id": id, "action": "cancel"}, "")
			close(release)
			if code != 200 {
				t.Fatal(code, string(body))
			}
			for i := 0; i < 200; i++ {
				pending, _ := filepath.Glob(filepath.Join(r.s.root, "B/.nxt-copy-"+id+"*"))
				if len(pending) == 0 {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			pending, _ := filepath.Glob(filepath.Join(r.s.root, "B/.nxt-copy-"+id+"*"))
			if len(pending) != 0 {
				t.Fatal("staging leaked", pending)
			}
			assertBytes(t, filepath.Join(r.s.root, "A/app.elf"), source)
			assertBytes(t, filepath.Join(r.s.root, "B/app.elf"), old)
		})
	}
}

func TestChangedSourceBeforeCommitKeepsDestinationAndMoveSource(t *testing.T) {
	for _, move := range []bool{false, true} {
		t.Run(map[bool]string{false: "copy", true: "move"}[move], func(t *testing.T) {
			r := newRig(t)
			source := filepath.Join(r.s.root, "A/app.elf")
			dest := filepath.Join(r.s.root, "B/app.elf")
			os.WriteFile(source, []byte("new patch"), 0644)
			os.WriteFile(dest, []byte("working old"), 0755)
			r.s.beforeFileCommit = func(string) { os.WriteFile(source, []byte("edited by another process after the copy"), 0644) }
			id := queueTestCopy(t, r, []string{"/A/app.elf"}, "/B", move)
			chooseConflict(t, r, nextConflict(t, r), "overwrite", false)
			if job := waitTask(t, r.s, id); job.State != "error" {
				t.Fatal(job)
			}
			assertBytes(t, source, []byte("edited by another process after the copy"))
			assertBytes(t, dest, []byte("working old"))
		})
	}
}
