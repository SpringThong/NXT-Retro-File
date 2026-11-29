// SPDX-License-Identifier: MIT
package main

import "fmt"

// Set by the Smart Pro S builder, never by remote metadata or a sharing client.
var deviceModel = "BrickPro"

func deviceKey() string {
	if deviceModel == "SmartProS" {
		return "smartpros"
	}
	return "brickpro"
}

func (s *Server) otaAssetName(v string) string {
	model := "BrickPro"
	if deviceKey() == "smartpros" {
		model = "SmartProS"
	}
	return fmt.Sprintf("NXT_Retro_File_v%s_%s_%s.zip", v, model, s.otaSlug())
}

func matchesDevice(key string, canvas []int) bool {
	if deviceKey() == "smartpros" {
		return key == "smartpros" && len(canvas) == 2 && canvas[0] == 1280 && canvas[1] == 720
	}
	// Original Brick Pro releases did not have device_key.
	return key == "" || key == "brickpro"
}
