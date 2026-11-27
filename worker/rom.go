// SPDX-License-Identifier: MIT
package main

import (
	"path"
	"strings"
)

type ROMProfile struct{ Key, Name, Apps, Suffix, Entry string }

func romProfile(name string) (ROMProfile, bool) {
	n := strings.ToLower(strings.NewReplacer(" ", "", "-", "", "_", "").Replace(name))
	switch n {
	case "", "nxredux":
		return ROMProfile{"nxredux", "NX Redux", "/Tools", ".pak", "launch.sh"}, true
	case "nextui":
		return ROMProfile{"nextui", "NextUI", "/Tools/tg5040", ".pak", "launch.sh"}, true
	case "stock", "trimuistock":
		return ROMProfile{"stock", "Stock", "/Apps", "", "launch.sh"}, true
	case "muos", "mustardos":
		return ROMProfile{"muos", "muOS", "/MUOS/application", "", "mux_launch.sh"}, true
	case "knulli":
		return ROMProfile{"knulli", "KNULLI", "/roms/ports", "", "launch.sh"}, true
	}
	return ROMProfile{}, false
}

func (s *Server) compatibleROM(value string) bool {
	p, ok := romProfile(value)
	return ok && p.Key == s.rom.Key
}

func (s *Server) appTarget(name string) string {
	if s.rom.Suffix != "" {
		name = strings.TrimSuffix(name, s.rom.Suffix) + s.rom.Suffix
	}
	return path.Join(s.rom.Apps, name)
}

func (s *Server) validAppTarget(p string) bool {
	clean, err := cleanPath(p)
	return err == nil && clean == p && path.Dir(p) == s.rom.Apps && validName(path.Base(p)) == nil && (s.rom.Suffix == "" || strings.HasSuffix(strings.ToLower(p), s.rom.Suffix))
}

func (s *Server) appPrefix(parts []string) (string, string) {
	base := strings.Split(strings.TrimPrefix(s.rom.Apps, "/"), "/")
	for offset := 0; offset <= 1; offset++ {
		end := offset + len(base)
		if len(parts) <= end+1 {
			continue
		}
		if strings.Join(parts[offset:end], "/") != strings.Join(base, "/") {
			continue
		}
		folder := parts[end]
		if s.rom.Suffix != "" && !strings.HasSuffix(strings.ToLower(folder), s.rom.Suffix) {
			continue
		}
		return strings.Join(parts[:end+1], "/") + "/", path.Join(s.rom.Apps, folder)
	}
	if len(parts) >= 2 && s.rom.Suffix != "" && strings.HasSuffix(strings.ToLower(parts[0]), s.rom.Suffix) {
		return parts[0] + "/", s.appTarget(parts[0])
	}
	return "", ""
}
