// SPDX-License-Identifier: MIT
package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

type hiddenListing struct {
	Entries []Entry `json:"entries"`
	Total   int     `json:"total"`
	Hidden  int     `json:"hidden"`
}

func listing(t *testing.T, r *rig, native bool, dir, extra string) (hiddenListing, map[string]Entry) {
	t.Helper()
	c, b := r.req(t, native, "GET", "/api/list?path="+url.QueryEscape(dir)+extra, nil, "")
	if c != 200 {
		t.Fatal(dir, extra, c, string(b))
	}
	var v hiddenListing
	if e := json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	names := map[string]Entry{}
	for _, entry := range v.Entries {
		names[entry.Name] = entry
	}
	return v, names
}
func hiddenCard(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	for _, d := range []string{".Trashes/501", ".system/lib", ".userdata", ".tmp_update", "Music/.cache"} {
		if e := os.MkdirAll(filepath.Join(r.s.root, d), 0755); e != nil {
			t.Fatal(e)
		}
	}
	for name, body := range map[string]string{".DS_Store": "store", "._cover.png": "fork", "note.txt": "note", ".Trashes/501/old.gba": "rom", ".system/lib/core.so": "core", "Music/.cache/index": "index", "Music/song.mp3": "song"} {
		if e := os.WriteFile(filepath.Join(r.s.root, name), []byte(body), 0644); e != nil {
			t.Fatal(e)
		}
	}
	return r
}
func TestHiddenEntriesAreOptInAndSystemStaysLocked(t *testing.T) {
	r := hiddenCard(t)
	r.login(t)
	for _, native := range []bool{true, false} {
		v, names := listing(t, r, native, "/", "")
		for name := range names {
			if name[0] == '.' {
				t.Fatal("hidden entry shown without asking", name)
			}
		}
		// .DS_Store, ._cover.png, .Trashes, .system, .userdata, .tmp_update, .nxtfile
		if v.Hidden != 7 || names["note.txt"].Name == "" {
			t.Fatal("hidden count", v.Hidden)
		}
		all, shown := listing(t, r, native, "/", "&hidden=1")
		if all.Hidden != 0 || all.Total != v.Total+7 {
			t.Fatal("hidden listing totals", all.Hidden, all.Total, v.Total)
		}
		for _, name := range []string{".DS_Store", "._cover.png", ".Trashes"} {
			if entry, ok := shown[name]; !ok || entry.Locked {
				t.Fatal("hidden entry must be listed and manageable", name, entry)
			}
		}
		for _, name := range []string{".system", ".userdata", ".tmp_update", ".nxtfile"} {
			if entry, ok := shown[name]; !ok || !entry.Locked {
				t.Fatal("system folder must be listed as locked", name, entry)
			}
			if c, _ := r.req(t, native, "GET", "/api/list?hidden=1&path=/"+name, nil, ""); c == 200 {
				t.Fatal("system folder opened", name)
			}
		}
		if _, inside := listing(t, r, native, "/.Trashes/501", "&hidden=1"); inside["old.gba"].Name == "" {
			t.Fatal("cannot browse a hidden folder")
		}
		_, folders := listing(t, r, native, "/", "&folders=1&hidden=1")
		if folders[".Trashes"].Name == "" || folders[".system"].Name != "" || folders[".DS_Store"].Name != "" {
			t.Fatal("destination picker", folders)
		}
	}
	if _, names := listing(t, r, true, "/Tools", "&hidden=1"); !names["NXT Retro File.pak"].Locked {
		t.Fatal("the running application must be listed as locked")
	}
}
func TestHiddenEntriesDeleteRenameCopyAndTrash(t *testing.T) {
	r := hiddenCard(t)
	r.login(t)
	id := queueNative(t, r, "/native/delete", map[string]any{"paths": []string{"/.Trashes", "/.DS_Store"}, "confirm": true})
	if result := taskResult(t, r, id); result.State != "done" {
		t.Fatal(result.Error)
	}
	if r.s.exists("/.Trashes") || r.s.exists("/.DS_Store") || !r.s.exists("/note.txt") {
		t.Fatal("wrong deletion scope")
	}
	id = queueNative(t, r, "/native/trash", map[string]any{"paths": []string{"/._cover.png"}})
	if result := taskResult(t, r, id); result.State != "done" || r.s.exists("/._cover.png") {
		t.Fatal("trash", result.Error)
	}
	if c, b := r.req(t, true, "POST", "/api/restore", map[string]string{"id": r.s.trash[0].ID}, ""); c != 200 || !r.s.exists("/._cover.png") {
		t.Fatal("restore", string(b))
	}
	if c, b := r.req(t, true, "POST", "/api/rename", map[string]string{"path": "/._cover.png", "name": "cover.png"}, ""); c != 200 || !r.s.exists("/cover.png") {
		t.Fatal("rename", string(b))
	}
	id = queueNative(t, r, "/api/copy", map[string]any{"paths": []string{"/Music/.cache"}, "dest": "/A"})
	if result := taskResult(t, r, id); result.State != "done" || !r.s.exists("/A/.cache/index") {
		t.Fatal("copy", result.Error)
	}
	for _, p := range []string{"/.system", "/.system/lib/core.so", "/.userdata", "/.tmp_update", "/.nxtfile", "/.SYSTEM"} {
		for _, route := range []string{"/native/delete", "/native/trash"} {
			if c, _ := r.req(t, true, "POST", route, map[string]any{"paths": []string{p}, "confirm": true}, ""); c == 200 {
				t.Fatal("system data removed", route, p)
			}
		}
		if c, _ := r.req(t, true, "POST", "/api/rename", map[string]string{"path": p, "name": "x"}, ""); c == 200 {
			t.Fatal("system data renamed", p)
		}
	}
	if !r.s.exists("/.system/lib/core.so") {
		t.Fatal("system file lost")
	}
}
func TestKeepBothPreservesHiddenNames(t *testing.T) {
	r := newRig(t)
	for name, want := range map[string]string{".profile": ".profile (2)", ".config.json": ".config (2).json", "song.mp3": "song (2).mp3"} {
		os.WriteFile(filepath.Join(r.s.root, "A", name), []byte("x"), 0644)
		if got, e := r.s.unique("/A", name); e != nil || got != want {
			t.Fatal(name, got, e)
		}
	}
}
