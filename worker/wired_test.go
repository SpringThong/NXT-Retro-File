// SPDX-License-Identifier: MIT
package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestWiredDetectionUsesROMTransport(t *testing.T) {
	root := t.TempDir()
	sys := filepath.Join(root, "sys")
	proc := filepath.Join(root, "proc")
	if got := probeWired(sys, proc); got.Available || got.Connected {
		t.Fatal(got)
	}
	p := filepath.Join(proc, "42", "comm")
	os.MkdirAll(filepath.Dir(p), 0755)
	os.WriteFile(p, []byte("adbd\n"), 0644)
	if got := probeWired(sys, proc); !got.Available || got.Connected {
		t.Fatal(got)
	}
	state := filepath.Join(sys, "class/udc/controller/state")
	os.MkdirAll(filepath.Dir(state), 0755)
	os.WriteFile(state, []byte("configured\n"), 0644)
	if got := probeWired(sys, proc); !got.Available || !got.Connected {
		t.Fatal(got)
	}
	os.WriteFile(state, []byte("not attached\n"), 0644)
	if got := probeWired(sys, proc); got.Connected {
		t.Fatal("charger/unplugged mistaken for a PC", got)
	}
	os.Remove(p)
	adb := filepath.Join(sys, "kernel/config/usb_gadget/g1/configs/c.1/ffs.adb")
	os.MkdirAll(filepath.Dir(adb), 0755)
	os.WriteFile(adb, nil, 0644)
	if got := probeWired(sys, proc); !got.Available {
		t.Fatal(got)
	}
}
func TestUSBForwardedAccessKeepsPINAndBlocksWifiPeers(t *testing.T) {
	r := newRig(t)
	r.login(t)
	r.s.usbProbe = func() WiredStatus { return WiredStatus{Available: true} }
	if c, b := r.req(t, true, "POST", "/native/share", map[string]any{"enabled": true, "mode": "usb"}, ""); c != 200 {
		t.Fatal(c, string(b))
	}
	if c, b := r.req(t, false, "GET", "/api/state", nil, ""); c != 200 {
		t.Fatal("forwarded authenticated browser", c, string(b))
	}
	for _, peer := range []string{"192.168.1.2:1234", "10.0.0.2:1234", "[::ffff:192.168.1.2]:1234", "invalid"} {
		q := httptest.NewRequest("GET", "http://brick/", nil)
		q.RemoteAddr = peer
		w := httptest.NewRecorder()
		r.s.middleware(false).ServeHTTP(w, q)
		if w.Code != 403 {
			t.Fatal("USB mode exposed on Wi-Fi", peer, w.Code)
		}
	}
	for _, peer := range []string{"127.0.0.1:1234", "[::1]:1234", "[::ffff:127.0.0.1]:1234"} {
		q := httptest.NewRequest("GET", "http://brick/api/state", nil)
		q.RemoteAddr = peer
		w := httptest.NewRecorder()
		r.s.middleware(false).ServeHTTP(w, q)
		if w.Code != 401 {
			t.Fatal("USB bypassed PIN/session", peer, w.Code)
		}
	}
	if c, _ := r.req(t, false, "GET", "/native/wired", nil, ""); c == 200 {
		t.Fatal("native USB API exposed through forwarded port")
	}
	if c, b := r.req(t, true, "POST", "/native/share", map[string]any{"enabled": false, "mode": "usb"}, ""); c != 200 {
		t.Fatal(c, string(b))
	}
	if c, _ := r.req(t, false, "GET", "/api/state", nil, ""); c != 403 {
		t.Fatal("USB sharing survived disable", c)
	}
}
func TestTransportSwitchWaitsForActiveData(t *testing.T) {
	r := newRig(t)
	r.login(t)
	r.s.usbProbe = func() WiredStatus { return WiredStatus{Available: true} }
	u, _ := uploadForControls(t, r, "switch.bin", 200)
	r.req(t, true, "POST", "/native/receive", map[string]any{"id": u.ID, "accept": true}, "")
	if c, _ := r.req(t, true, "POST", "/native/share", map[string]any{"enabled": true, "mode": "usb"}, ""); c == 200 {
		t.Fatal("changed transport while receiving")
	}
	uploadAction(t, r, u.ID, "pause")
	if c, b := r.req(t, true, "POST", "/native/share", map[string]any{"enabled": true, "mode": "usb"}, ""); c != 200 {
		t.Fatal(c, string(b))
	}
	r.s.usbProbe = func() WiredStatus { return WiredStatus{} }
	if c, _ := r.req(t, true, "POST", "/native/share", map[string]any{"enabled": true, "mode": "usb"}, ""); c == 200 {
		t.Fatal("claimed unsupported USB was ready")
	}
}
