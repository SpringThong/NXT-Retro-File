// SPDX-License-Identifier: MIT
package main

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

func TestROMInstallTargetsAndWrongROMRefusal(t *testing.T) {
	for _, name := range []string{"NX Redux", "NextUI", "Stock", "muOS", "KNULLI"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("NXT_FILE_ROM", name)
			r := newRig(t)
			profile := r.s.rom
			if e := os.MkdirAll(filepath.Join(r.s.root, filepath.FromSlash(strings.TrimPrefix(profile.Apps, "/"))), 0755); e != nil {
				t.Fatal(e)
			}
			folder := "Example" + profile.Suffix
			prefix := strings.TrimPrefix(profile.Apps, "/") + "/" + folder + "/"
			meta, _ := json.Marshal(map[string]string{"name": "Example", "version": "1.0", "rom": name})
			files := map[string][]byte{prefix + profile.Entry: []byte("#!/bin/sh\nexit 0\n"), prefix + "pak.json": meta, prefix + "data/default.txt": []byte("keep")}
			if profile.Key == "stock" {
				files[prefix+"config.json"] = []byte(`{"label":"Example","launch":"launch.sh"}`)
			}
			packageZIP(t, r, "rom.zip", files)
			plan, e := r.s.inspectInstall("/Downloads/rom.zip")
			if e != nil {
				t.Fatal(e)
			}
			want := path.Join(profile.Apps, folder)
			if len(plan.Targets) != 1 || plan.Targets[0].Path != want {
				t.Fatal("wrong ROM destination", plan.Targets, want)
			}
			job := &Task{ID: randomID(), Name: "Install", State: "queued", Op: "install", Install: plan}
			if e = r.s.enqueue(job); e != nil {
				t.Fatal(e)
			}
			if got := waitTask(t, r.s, job.ID); got.State != "done" {
				t.Fatal(got.State, got.Error)
			}
			if !r.s.exists(path.Join(want, profile.Entry)) {
				t.Fatal("entry missing at ROM destination", want)
			}
			badROM := "Stock"
			if name == "Stock" {
				badROM = "NextUI"
			}
			badMeta, _ := json.Marshal(map[string]string{"name": "Example", "version": "1.0", "rom": badROM})
			files[prefix+"pak.json"] = badMeta
			packageZIP(t, r, "wrong-rom.zip", files)
			if _, e = r.s.inspectInstall("/Downloads/wrong-rom.zip"); e == nil {
				t.Fatal("wrong-ROM application accepted")
			}
			if r.s.validAppTarget("/Tools/../Apps/Escape") || r.s.validAppTarget(path.Join(profile.Apps, "subdir", "Escape"+profile.Suffix)) {
				t.Fatal("escaped app target accepted")
			}
		})
	}
}

func TestNextUIPackageDoesNotInstallAtToolsRoot(t *testing.T) {
	t.Setenv("NXT_FILE_ROM", "NextUI")
	r := newRig(t)
	files := map[string][]byte{"Tools/Wrong.pak/launch.sh": []byte("#!/bin/sh\n"), "Tools/Wrong.pak/pak.json": []byte(`{"name":"Wrong","rom":"NextUI"}`)}
	packageZIP(t, r, "wrong-layout.zip", files)
	if _, e := r.s.inspectInstall("/Downloads/wrong-layout.zip"); e == nil {
		t.Fatal("NextUI Tools/tg5040 layout bypassed")
	}
}
