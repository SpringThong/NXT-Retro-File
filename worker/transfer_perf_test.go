// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func benchmarkTransferServer(b *testing.B) *Server {
	b.Helper()
	root := b.TempDir()
	data := filepath.Join(root, "Tools", "NXT Retro File.pak", "data")
	if e := os.MkdirAll(data, 0755); e != nil {
		b.Fatal(e)
	}
	s, e := newServer(root, data)
	if e != nil {
		b.Fatal(e)
	}
	b.Cleanup(func() { close(s.stop); <-s.jobsDone; s.rootFD.Close() })
	s.enabled = true
	return s
}

type segmentedNetworkReader struct{ io.Reader }

func (r segmentedNetworkReader) Read(p []byte) (int, error) {
	if len(p) > 8192 {
		p = p[:8192]
	}
	return r.Reader.Read(p)
}
func BenchmarkReceive64MiB(b *testing.B)              { benchmarkReceive(b, false) }
func BenchmarkReceiveNetworkChunks64MiB(b *testing.B) { benchmarkReceive(b, true) }
func benchmarkReceive(b *testing.B, segmented bool) {
	s := benchmarkTransferServer(b)
	u := &Upload{ID: randomID(), Ticket: randomID(), Name: "bench.bin", Dest: "/", State: "accepted", Size: int64(b.N) * 64 * 1024 * 1024}
	s.uploads[u.ID] = u
	f, e := s.openFile("/.nxtfile/staging/"+u.ID+".part", syscall.O_CREAT|syscall.O_WRONLY, 0600)
	if e != nil {
		b.Fatal(e)
	}
	f.Close()
	block := bytes.Repeat([]byte{42}, 1024*1024)
	b.SetBytes(64 * 1024 * 1024)
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		for k := 0; k < 64; k++ {
			var reader io.Reader = bytes.NewReader(block)
			if segmented {
				reader = segmentedNetworkReader{reader}
			}
			q := httptest.NewRequest("PUT", "/api/uploads/"+u.ID+"?offset="+strconv.FormatInt(u.Offset, 10), reader)
			q.ContentLength = int64(len(block))
			q.Header.Set("X-NXT-Upload", u.Ticket)
			w := httptest.NewRecorder()
			s.uploadRoute(w, q, u.ID)
			if w.Code != 200 {
				b.Fatal(w.Code, w.Body.String())
			}
		}
	}
}
func BenchmarkNativeStateLargeFolder(b *testing.B) {
	s := benchmarkTransferServer(b)
	g := &Upload{ID: randomID(), Ticket: randomID(), Directory: true, State: "accepted", Name: "Large folder", Fingerprint: strings.Repeat("file-name-0123456789,", 20000)}
	s.uploads[g.ID] = g
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		s.state(w)
		if w.Code != 200 {
			b.Fatal(w.Code)
		}
	}
}
