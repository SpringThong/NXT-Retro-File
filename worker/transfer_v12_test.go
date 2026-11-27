// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRestartResumes32MiBWindowFromStaging(t *testing.T) {
	r := newRig(t)
	r.login(t)
	payload := bytes.Repeat([]byte{0x5a}, 32*1024*1024)
	u, ticket := uploadForControls(t, r, "large.bin", len(payload)+1)
	r.req(t, true, "POST", "/native/receive", map[string]any{"id": u.ID, "accept": true}, "")
	if c, b := r.req(t, false, "PUT", "/api/uploads/"+u.ID+"?offset=0", payload, ticket); c != 200 {
		t.Fatal(c, string(b))
	}
	// Durable approval predates progress. Startup must reconcile the real inode.
	s, e := newServer(r.s.root, r.s.data)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { close(s.stop); <-s.jobsDone; time.Sleep(100 * time.Millisecond); s.rootFD.Close() }()
	got := s.uploads[u.ID]
	if got.Offset != int64(len(payload)) || got.State != "accepted" {
		t.Fatal("restart offset lost", got.Offset, got.State)
	}
	content, e := os.ReadFile(filepath.Join(s.root, ".nxtfile/staging", u.ID+".part"))
	if e != nil || !bytes.Equal(content, payload) {
		t.Fatal("staging bytes changed", e)
	}
}

type waitingStateWriter struct {
	started, release chan struct{}
	header           http.Header
}

func (w *waitingStateWriter) Header() http.Header { return w.header }
func (w *waitingStateWriter) WriteHeader(int)     {}
func (w *waitingStateWriter) Write(b []byte) (int, error) {
	close(w.started)
	<-w.release
	return len(b), nil
}
func TestSlowStatusClientDoesNotBlockCancel(t *testing.T) {
	r := newRig(t)
	r.login(t)
	u, _ := uploadForControls(t, r, "cancel.bin", 200)
	w := &waitingStateWriter{make(chan struct{}), make(chan struct{}), http.Header{}}
	stateDone := make(chan struct{})
	go func() { r.s.state(w); close(stateDone) }()
	<-w.started
	controlDone := make(chan struct{})
	go func() { defer close(controlDone); uploadAction(t, r, u.ID, "cancel") }()
	blocked := false
	select {
	case <-controlDone:
	case <-time.After(time.Second):
		blocked = true
	}
	close(w.release)
	<-stateDone
	<-controlDone
	if blocked {
		t.Fatal("slow status response held the transfer-control mutex")
	}
	assertTransferGone(t, r, u.ID)
}
func TestNativeFolderStatusIsBounded(t *testing.T) {
	r := newRig(t)
	fingerprint := strings.Repeat("unneeded-resume-manifest,", 20000)
	r.s.mu.Lock()
	r.s.uploads["fixture"] = &Upload{ID: "fixture", State: "accepted", Directory: true, Fingerprint: fingerprint}
	r.s.mu.Unlock()
	c, b := r.req(t, true, "GET", "/native/state", nil, "")
	if c != 200 || len(b) > 20000 {
		t.Fatal("native state carried folder identity", c, len(b))
	}
	var state map[string]any
	if json.Unmarshal(b, &state) != nil {
		t.Fatal("invalid state")
	}
}

func TestResumedChunkClearsInterruptedMessage(t *testing.T) {
	r := newRig(t)
	r.login(t)
	u, ticket := uploadForControls(t, r, "interrupted.bin", 8)
	r.req(t, true, "POST", "/native/receive", map[string]any{"id": u.ID, "accept": true}, "")
	q := httptest.NewRequest("PUT", "/api/uploads/"+u.ID+"?offset=0", bytes.NewReader([]byte("abcd")))
	q.ContentLength = 8
	q.Header.Set("X-NXT-Upload", ticket)
	w := httptest.NewRecorder()
	r.s.uploadRoute(w, q, u.ID)
	if w.Code != 409 {
		t.Fatal("short body accepted", w.Code)
	}
	if c, b := r.req(t, false, "PUT", "/api/uploads/"+u.ID+"?offset=4", []byte("efgh"), ticket); c != 200 {
		t.Fatal(c, string(b))
	}
	r.s.mu.Lock()
	message := r.s.uploads[u.ID].Error
	r.s.mu.Unlock()
	if message != "" {
		t.Fatal("resumed transfer kept stale interruption", message)
	}
}
