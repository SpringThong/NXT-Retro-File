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
func TestHiddenEntriesAreOptInAndOnlyAppFoldersAreLocked(t *testing.T) {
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
		for _, name := range []string{".DS_Store", "._cover.png", ".Trashes", ".system", ".userdata", ".tmp_update"} {
			if entry, ok := shown[name]; !ok || entry.Locked {
				t.Fatal("hidden entry must be listed and manageable", name, entry)
			}
		}
		if !shown[".nxtfile"].Locked {
			t.Fatal("the private store must be listed as locked", shown[".nxtfile"])
		}
		for _, name := range []string{"/.nxtfile", "/.NXTFILE/trash", "/Tools/NXT Retro File.pak"} {
			if c, _ := r.req(t, native, "GET", "/api/list?hidden=1&path="+url.QueryEscape(name), nil, ""); c == 200 {
				t.Fatal("app folder opened", name)
			}
		}
		if _, inside := listing(t, r, native, "/.system/lib", "&hidden=1"); inside["core.so"].Name == "" {
			t.Fatal("cannot browse a ROM folder")
		}
		if _, inside := listing(t, r, native, "/.Trashes/501", "&hidden=1"); inside["old.gba"].Name == "" {
			t.Fatal("cannot browse a hidden folder")
		}
		_, folders := listing(t, r, native, "/", "&folders=1&hidden=1")
		if folders[".Trashes"].Name == "" || folders[".system"].Name == "" || folders[".nxtfile"].Name != "" || folders[".DS_Store"].Name != "" {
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
	for _, p := range []string{"/.nxtfile", "/.nxtfile/trash", "/.NXTFILE", "/Tools/NXT Retro File.pak", "/Tools/NXT Retro File.pak/data"} {
		for _, route := range []string{"/native/delete", "/native/trash"} {
			if c, _ := r.req(t, true, "POST", route, map[string]any{"paths": []string{p}, "confirm": true}, ""); c == 200 {
				t.Fatal("app data removed", route, p)
			}
		}
		if c, _ := r.req(t, true, "POST", "/api/rename", map[string]string{"path": p, "name": "x"}, ""); c == 200 {
			t.Fatal("app data renamed", p)
		}
	}
	if !r.s.exists("/.nxtfile/trash") || !r.s.exists("/Tools/NXT Retro File.pak/data") {
		t.Fatal("app data lost")
	}
}

// The Wi-Fi/USB page opens with the handheld's Tệp ẩn setting.
func TestPageFollowsDeviceHiddenSetting(t *testing.T) {
	r := hiddenCard(t)
	r.login(t)
	prefs := filepath.Join(r.s.data, "preferences.json")
	for _, c := range []struct {
		prefs string
		want  bool
	}{{"", false}, {`{"dark":true,"hidden":true,"left":"/Music"}`, true}, {`{"hidden":false}`, false}, {`{"hidden":tr`, false}} {
		os.Remove(prefs)
		if c.prefs != "" {
			os.WriteFile(prefs, []byte(c.prefs), 0600)
		}
		code, b := r.req(t, false, "GET", "/api/state", nil, "")
		var v struct {
			ShowHidden *bool `json:"show_hidden"`
		}
		if code != 200 || json.Unmarshal(b, &v) != nil || v.ShowHidden == nil || *v.ShowHidden != c.want {
			t.Fatal(c.prefs, code, string(b))
		}
	}
}

// ROM folders are the user's: every operation must work, on the device and over the page.
func TestSystemFoldersAreFullyEditable(t *testing.T) {
	r := hiddenCard(t)
	r.login(t)
	done := func(id string) {
		t.Helper()
		if result := taskResult(t, r, id); result.State != "done" {
			t.Fatal(result.Name, result.Error)
		}
	}
	os.WriteFile(filepath.Join(r.s.root, ".userdata/settings.txt"), []byte("volume=5"), 0644)
	done(queueNative(t, r, "/api/copy", map[string]any{"paths": []string{"/.system", "/.userdata"}, "dest": "/B"}))
	if !r.s.exists("/B/.system/lib/core.so") || !r.s.exists("/B/.userdata/settings.txt") || !r.s.exists("/.system/lib/core.so") {
		t.Fatal("copy out")
	}
	done(queueNative(t, r, "/api/copy", map[string]any{"paths": []string{"/note.txt"}, "dest": "/.system/lib"}))
	done(queueNative(t, r, "/api/copy", map[string]any{"paths": []string{"/Music/song.mp3"}, "dest": "/.userdata", "move": true}))
	if !r.s.exists("/.system/lib/note.txt") || !r.s.exists("/.userdata/song.mp3") || r.s.exists("/Music/song.mp3") {
		t.Fatal("copy or move in")
	}
	for _, native := range []bool{true, false} {
		if c, b := r.req(t, native, "POST", "/api/mkdir", map[string]string{"path": "/.tmp_update", "name": map[bool]string{true: "a", false: "b"}[native]}, ""); c != 200 {
			t.Fatal("mkdir", native, string(b))
		}
	}
	if c, b := r.req(t, true, "POST", "/api/rename", map[string]string{"path": "/.system/lib/core.so", "name": "core-old.so"}, ""); c != 200 || !r.s.exists("/.system/lib/core-old.so") {
		t.Fatal("rename", string(b))
	}
	if c, b := r.req(t, false, "GET", "/api/download?path=/.userdata/settings.txt", nil, ""); c != 200 || string(b) != "volume=5" {
		t.Fatal("download", c, string(b))
	}
	done(queueNative(t, r, "/native/trash", map[string]any{"paths": []string{"/.userdata"}}))
	if c, b := r.req(t, true, "POST", "/api/restore", map[string]string{"id": r.s.trash[0].ID}, ""); c != 200 || !r.s.exists("/.userdata/settings.txt") {
		t.Fatal("restore", string(b))
	}
	done(queueNative(t, r, "/native/delete", map[string]any{"paths": []string{"/.system", "/.tmp_update", "/.userdata"}, "confirm": true}))
	if r.s.exists("/.system") || r.s.exists("/.tmp_update") || r.s.exists("/.userdata") || !r.s.exists("/B/.system/lib/core.so") {
		t.Fatal("delete scope")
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
