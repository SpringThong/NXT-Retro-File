// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testDevice(t *testing.T, model string) {
	t.Helper()
	old := deviceModel
	deviceModel = model
	t.Cleanup(func() { deviceModel = old })
	t.Setenv("NXT_FILE_ROM", "Stock")
}

func TestOTADeviceIsolation(t *testing.T) {
	for _, model := range []string{"BrickPro", "SmartProS"} {
		t.Run(model, func(t *testing.T) {
			testDevice(t, model)
			r := newRig(t)
			wanted := "NXT_Retro_File_v99.0_" + model + "_Stock.zip"
			if r.s.otaAssetName("99.0") != wanted {
				t.Fatal(r.s.otaAssetName("99.0"))
			}
			for _, wrong := range []string{"device", "canvas"} {
				t.Run(wrong, func(t *testing.T) {
					payload := otaTestZip(t, r.s, "99.0", func(files map[string][]byte) {
						var info map[string]any
						json.Unmarshal(files["build-info.json"], &info)
						if model == "SmartProS" {
							if wrong == "device" {
								info["device_key"] = "brickpro"
							} else {
								info["physical_canvas"] = []int{1024, 768}
							}
						} else {
							info["device_key"] = "smartpros"
							info["physical_canvas"] = []int{1280, 720}
						}
						files["build-info.json"], _ = json.Marshal(info)
					})
					path := filepath.Join(t.TempDir(), "wrong.zip")
					os.WriteFile(path, payload, 0600)
					if err := r.s.prepareOTA(context.Background(), path, "99.0"); err == nil {
						t.Fatal("cross-device or wrong-resolution package accepted")
					}
				})
			}
			payload := otaTestZip(t, r.s, "99.0", nil)
			release := otaTestRelease(r.s, "99.0", "Đúng mẫu máy.\nDÒNG CUỐI.", payload)
			other := "SmartProS"
			if model == "SmartProS" {
				other = "BrickPro"
			}
			wrongRelease := release
			wrongRelease.Assets = append([]githubAsset(nil), release.Assets...)
			wrongRelease.Assets[0].Name = strings.Replace(wanted, model, other, 1)
			otaHTTP(t, r.s, serveOTA(r.s, wrongRelease, payload))
			if err := r.s.otaCheck(); err != nil {
				t.Fatal(err)
			}
			if status := waitOTA(t, r.s, "error"); !strings.Contains(status.Error, wanted) {
				t.Fatal("wrong model filename selected", status)
			}
			otaHTTP(t, r.s, serveOTA(r.s, release, payload))
			if err := r.s.otaCheck(); err != nil {
				t.Fatal(err)
			}
			waitOTA(t, r.s, "available")
			if err := r.s.otaDownload(); err != nil {
				t.Fatal(err)
			}
			if status := waitOTA(t, r.s, "ready", "error"); status.State != "ready" {
				t.Fatal(status)
			}
			plan, err := readOTAPlan(r.s.appDir(), "pending.json")
			if err != nil || plan.Device != deviceKey() {
				t.Fatal(plan, err)
			}
			plan.Device = other
			b, _ := json.Marshal(plan)
			os.WriteFile(filepath.Join(r.s.otaDir(), "pending.json"), b, 0600)
			if _, err := readOTAPlan(r.s.appDir(), "pending.json"); err == nil {
				t.Fatal("cross-device journal accepted")
			}
		})
	}
}

func TestOTABuiltSmartProSPackage(t *testing.T) {
	path := os.Getenv("NXT_TEST_SMARTPROS_PACKAGE")
	if path == "" {
		t.Skip("set NXT_TEST_SMARTPROS_PACKAGE to verify the final Smart Pro S ZIP")
	}
	testDevice(t, "SmartProS")
	if os.Getenv("NXT_TEST_SMARTPROS_ROM") == "NXRedux" {
		t.Setenv("NXT_FILE_ROM", "NX Redux")
	}
	r := newRig(t)
	if err := os.MkdirAll(r.s.otaDir(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := r.s.prepareOTA(context.Background(), path, version); err != nil {
		t.Fatal(err)
	}
	plan, err := readOTAPlan(r.s.appDir(), "pending.json")
	if err != nil || plan.Device != "smartpros" || len(plan.Files) < 30 {
		t.Fatal(plan, err)
	}
	prefs := []byte(`{"keep":"settings and transfer history"}`)
	os.WriteFile(filepath.Join(r.s.data, "my-settings.json"), prefs, 0600)
	if err := applyOTAWithVersionCheck(r.s.appDir(), func(string, otaPlan) error { return nil }); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(r.s.data, "my-settings.json"))
	if string(got) != string(prefs) {
		t.Fatal("user data lost")
	}
	t.Log("Smart Pro S final ZIP: device, Stock paths, all checksums, transaction and preserved user data passed")
}
