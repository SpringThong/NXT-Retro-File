// SPDX-License-Identifier: MIT
package main

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type WiredStatus struct {
	Available  bool   `json:"available"`
	Connected  bool   `json:"connected"`
	Message    string `json:"message"`
	DevicePort int    `json:"device_port"`
}

// Use the ROM's existing ADB transport. Never export the mounted card as a
// block device, rebind a gadget controller, or change a persistent ROM setting.
func probeWired(sysRoot, procRoot string) WiredStatus {
	status := WiredStatus{Message: "Chưa thấy ADB của ROM. Bật ADB/USB debug trong ROM nếu có, rồi mở lại mục này."}
	gadgets, _ := filepath.Glob(filepath.Join(sysRoot, "kernel/config/usb_gadget/*/configs/*/*"))
	for _, p := range gadgets {
		if strings.Contains(strings.ToLower(filepath.Base(p)), "adb") {
			status.Available = true
			break
		}
	}
	legacy, _ := os.ReadFile(filepath.Join(sysRoot, "class/android_usb/android0/functions"))
	for _, f := range strings.Split(strings.TrimSpace(string(legacy)), ",") {
		if f == "adb" {
			status.Available = true
		}
	}
	if !status.Available {
		processes, _ := filepath.Glob(filepath.Join(procRoot, "[0-9]*/comm"))
		for _, p := range processes {
			name, _ := os.ReadFile(p)
			if strings.TrimSpace(string(name)) == "adbd" {
				status.Available = true
				break
			}
		}
	}
	states, _ := filepath.Glob(filepath.Join(sysRoot, "class/udc/*/state"))
	for _, p := range states {
		state, _ := os.ReadFile(p)
		if strings.TrimSpace(string(state)) == "configured" {
			status.Connected = true
			break
		}
	}
	if status.Available {
		status.Message = "ADB của ROM đã sẵn sàng. Cắm cáp dữ liệu, chạy Start_USB_Windows.bat trên PC và nhập PIN của Brick."
		if !status.Connected {
			status.Message = "Có ADB của ROM. Đang chờ cáp USB dữ liệu / PC nhận thiết bị."
		}
	}
	return status
}
func loopbackPeer(address string) bool {
	host, _, e := net.SplitHostPort(address)
	if e != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
func (s *Server) wiredStatus() WiredStatus {
	v := s.usbProbe()
	v.DevicePort = s.lanPort
	return v
}
func (s *Server) wiredState(w http.ResponseWriter) { reply(w, s.wiredStatus()) }
