// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func uploadForControls(t *testing.T, r *rig, name string, size int) (Upload, string) {
	t.Helper()
	c, b := r.req(t, false, "POST", "/api/uploads", map[string]any{"name": name, "size": size, "dest": "/Downloads", "fingerprint": name}, "")
	var out struct {
		Upload Upload
		Ticket string
	}
	if c != 200 || json.Unmarshal(b, &out) != nil {
		t.Fatal(c, string(b))
	}
	return out.Upload, out.Ticket
}

func uploadAction(t *testing.T, r *rig, id, action string) {
	t.Helper()
	if c, b := r.req(t, true, "POST", "/native/receive", map[string]any{"id": id, "action": action}, ""); c != 200 {
		t.Fatal(c, string(b))
	}
}

func assertTransferGone(t *testing.T, r *rig, id string) {
	t.Helper()
	_, b := r.req(t, true, "GET", "/native/state", nil, "")
	var state struct {
		Incoming []Upload
		Tasks    []Task
	}
	if e := json.Unmarshal(b, &state); e != nil {
		t.Fatal(e)
	}
	for _, u := range state.Incoming {
		if u.ID == id {
			t.Fatal("canceled upload still visible", string(b))
		}
	}
	for _, task := range state.Tasks {
		if task.ID == id {
			t.Fatal("canceled task still visible", string(b))
		}
	}
}

func TestUploadControlsPreservePausedBytesAndCancelPermanently(t *testing.T) {
	r := newRig(t)
	r.login(t)
	payload := []byte("first half and remaining bytes")
	u, ticket := uploadForControls(t, r, "controls.bin", len(payload))
	// A browser ticket cannot approve a pending transfer, or control another one.
	for _, action := range []string{"pause", "resume"} {
		if c, _ := r.req(t, false, "POST", "/api/uploads/"+u.ID+"?action="+action, map[string]any{}, ticket); c == 200 {
			t.Fatal("pending transfer accepted via control", action)
		}
	}
	if c, _ := r.req(t, false, "POST", "/api/uploads/"+u.ID+"?action=cancel", map[string]any{}, randomID()); c != 403 {
		t.Fatal("wrong ticket permitted", c)
	}
	r.req(t, true, "POST", "/native/receive", map[string]any{"id": u.ID, "accept": true}, "")
	if c, b := r.req(t, false, "PUT", "/api/uploads/"+u.ID+"?offset=0", payload[:10], ticket); c != 200 {
		t.Fatal(c, string(b))
	}
	uploadAction(t, r, u.ID, "pause")
	if c, _ := r.req(t, false, "PUT", "/api/uploads/"+u.ID+"?offset=10", payload[10:], ticket); c != 409 {
		t.Fatal("paused upload wrote", c)
	}
	part := filepath.Join(r.s.root, ".nxtfile/staging", u.ID+".part")
	if b, e := os.ReadFile(part); e != nil || !bytes.Equal(b, payload[:10]) {
		t.Fatal("pause lost bytes", e)
	}
	uploadAction(t, r, u.ID, "resume")
	if c, b := r.req(t, false, "PUT", "/api/uploads/"+u.ID+"?offset=10", payload[10:], ticket); c != 200 {
		t.Fatal(c, string(b))
	}
	uploadAction(t, r, u.ID, "pause")
	uploadAction(t, r, u.ID, "cancel")
	uploadAction(t, r, u.ID, "cancel") // Retry is harmless.
	assertTransferGone(t, r, u.ID)
	if _, e := os.Stat(part); !os.IsNotExist(e) {
		t.Fatal("canceled bytes retained", e)
	}
	for _, body := range []map[string]any{{"id": u.ID, "accept": true}, {"id": u.ID, "action": "resume"}} {
		if c, _ := r.req(t, true, "POST", "/native/receive", body, ""); c == 200 {
			t.Fatal("canceled upload resurrected")
		}
	}
	if c, _ := r.req(t, false, "POST", "/api/uploads/"+u.ID+"?finish=1", map[string]any{}, ticket); c == 200 {
		t.Fatal("canceled upload committed")
	}
	if _, e := os.Stat(filepath.Join(r.s.root, "Downloads/controls.bin")); !os.IsNotExist(e) {
		t.Fatal("canceled destination exists", e)
	}
	_, b := r.req(t, false, "GET", "/api/uploads/"+u.ID, nil, ticket)
	json.Unmarshal(b, &u)
	if u.State != "canceled" {
		t.Fatal("sender cannot observe cancel", string(b))
	}
	// A reload must not turn canceled transfers back into paused/error entries.
	s, e := newServer(r.s.root, r.s.data)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { close(s.stop); <-s.jobsDone; time.Sleep(100 * time.Millisecond); s.rootFD.Close() }()
	if s.uploads[u.ID].State != "canceled" {
		t.Fatal("canceled state lost on restart")
	}
}

type waitingUploadBody struct {
	started, release chan struct{}
	data             []byte
	read             bool
}

func (b *waitingUploadBody) Read(p []byte) (int, error) {
	if b.read {
		return 0, io.EOF
	}
	b.read = true
	close(b.started)
	<-b.release
	return copy(p, b.data), nil
}

func TestCancelUploadDuringBlockedBodyRead(t *testing.T) {
	r := newRig(t)
	r.login(t)
	u, ticket := uploadForControls(t, r, "inflight.bin", 4)
	r.req(t, true, "POST", "/native/receive", map[string]any{"id": u.ID, "accept": true}, "")
	body := &waitingUploadBody{started: make(chan struct{}), release: make(chan struct{}), data: []byte("data")}
	req := httptest.NewRequest("PUT", "/api/uploads/"+u.ID+"?offset=0", body)
	req.ContentLength = 4
	req.Header.Set("X-NXT-Upload", ticket)
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { r.s.uploadRoute(w, req, u.ID); close(done) }()
	select {
	case <-body.started:
	case <-time.After(2 * time.Second):
		t.Fatal("write did not start")
	}
	uploadAction(t, r, u.ID, "cancel")
	assertTransferGone(t, r, u.ID)
	close(body.release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("canceled body did not return")
	}
	r.s.mu.Lock()
	state, offset, busy := r.s.uploads[u.ID].State, r.s.uploads[u.ID].Offset, r.s.uploads[u.ID].Busy
	r.s.mu.Unlock()
	if state != "canceled" || offset != 0 || busy || w.Code != http.StatusConflict {
		t.Fatal("late body resurrected transfer", state, offset, busy, w.Code)
	}
	if _, e := os.Stat(filepath.Join(r.s.root, ".nxtfile/staging", u.ID+".part")); !os.IsNotExist(e) {
		t.Fatal("orphan staging file", e)
	}
}

func TestFolderPauseResumeCancelKeepsCompletedFiles(t *testing.T) {
	r := newRig(t)
	r.login(t)
	_, b := r.req(t, false, "POST", "/api/folders", map[string]any{"name": "Folder", "dest": "/Downloads", "entries": []map[string]any{{"path": "done.txt", "size": 4}, {"path": "partial.txt", "size": 9}}, "fingerprint": "controls"}, "")
	var group struct {
		Upload Upload
		Ticket string
	}
	if e := json.Unmarshal(b, &group); e != nil {
		t.Fatal(e, string(b))
	}
	r.req(t, true, "POST", "/native/receive", map[string]any{"id": group.Upload.ID, "accept": true}, "")
	var partial Upload
	for _, name := range []string{"done.txt", "partial.txt"} {
		_, b = r.req(t, false, "POST", "/api/folder-entry", map[string]any{"id": group.Upload.ID, "ticket": group.Ticket, "path": name}, "")
		var child struct {
			Upload Upload
			Ticket string
		}
		json.Unmarshal(b, &child)
		if c, b := r.req(t, false, "PUT", "/api/uploads/"+child.Upload.ID+"?offset=0", []byte("data"), child.Ticket); c != 200 {
			t.Fatal(c, string(b))
		}
		if name == "done.txt" {
			if c, b := r.req(t, false, "POST", "/api/uploads/"+child.Upload.ID+"?finish=1", map[string]any{}, child.Ticket); c != 200 {
				t.Fatal(c, string(b))
			}
		} else {
			partial = child.Upload
		}
	}
	uploadAction(t, r, group.Upload.ID, "pause")
	r.s.mu.Lock()
	state := r.s.uploads[partial.ID].State
	r.s.mu.Unlock()
	if state != "paused" {
		t.Fatal("folder child not paused", state)
	}
	uploadAction(t, r, group.Upload.ID, "resume")
	uploadAction(t, r, group.Upload.ID, "cancel")
	assertTransferGone(t, r, group.Upload.ID)
	if _, e := os.Stat(filepath.Join(r.s.root, ".nxtfile/staging", partial.ID+".part")); !os.IsNotExist(e) {
		t.Fatal("folder partial retained", e)
	}
	if got, e := os.ReadFile(filepath.Join(r.s.root, "Downloads/Folder/done.txt")); e != nil || string(got) != "data" {
		t.Fatal("completed folder file lost", e)
	}
	if c, _ := r.req(t, false, "POST", "/api/folders/"+group.Upload.ID+"?finish=1", map[string]any{}, group.Ticket); c == 200 {
		t.Fatal("canceled folder committed")
	}
}

func TestCopyMovePauseResumeAndCancelLeaveQueueUsable(t *testing.T) {
	for _, op := range []string{"copy", "move"} {
		t.Run(op, func(t *testing.T) {
			r := newRig(t)
			os.WriteFile(filepath.Join(r.s.root, "A/source.txt"), []byte("keep"), 0644)
			job := &Task{ID: randomID(), Name: op, State: "paused", Paths: []string{"/A/source.txt"}, Dest: "/B", Op: op}
			if e := r.s.enqueue(job); e != nil {
				t.Fatal(e)
			}
			if c, b := r.req(t, true, "POST", "/api/task", map[string]any{"id": job.ID, "action": "cancel"}, ""); c != 200 {
				t.Fatal(c, string(b))
			}
			assertTransferGone(t, r, job.ID)
			next := &Task{ID: randomID(), Name: op, State: "paused", Paths: []string{"/A/source.txt"}, Dest: "/B", Op: op}
			if e := r.s.enqueue(next); e != nil {
				t.Fatal(e)
			}
			if c, b := r.req(t, true, "POST", "/api/task", map[string]any{"id": next.ID, "action": "resume"}, ""); c != 200 {
				t.Fatal(c, string(b))
			}
			waitTask(t, r.s, next.ID)
			r.s.mu.Lock()
			state := job.State
			reserved := job.Reserved
			r.s.mu.Unlock()
			if state != "canceled" || reserved != 0 {
				t.Fatal("canceled job resurrected", state, reserved)
			}
			if got, e := os.ReadFile(filepath.Join(r.s.root, "B/source.txt")); e != nil || string(got) != "keep" {
				t.Fatal("queue stuck or bytes changed", e)
			}
			if op == "copy" {
				if _, e := os.Stat(filepath.Join(r.s.root, "A/source.txt")); e != nil {
					t.Fatal("copy lost source", e)
				}
			}
			matches, _ := filepath.Glob(filepath.Join(r.s.root, "B/.nxt-copy-*"))
			if len(matches) != 0 {
				t.Fatal("temporary copy retained", matches)
			}
		})
	}
}
