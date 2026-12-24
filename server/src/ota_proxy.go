/*
SPDX-FileCopyrightText: 2026 M5Stack Technology CO LTD
SPDX-License-Identifier: MIT
Alfred StackChan Server: OTA endpoint with optional ai.public_ws_url override.
*/

package ai

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
)

var otaCtx = gctx.New()

func HandleOTA(w http.ResponseWriter, r *http.Request) {
	cfg := g.Cfg()
	publicWsURL := cfg.MustGet(otaCtx, "ai.public_ws_url", "").String()

	var resp map[string]any
	if publicWsURL != "" {
		resp = map[string]any{
			"websocket": map[string]any{
				"url":     publicWsURL,
				"token":   "",
				"version": 3,
			},
		}
	} else {
		localHost := cfg.MustGet(otaCtx, "ai.local_host", "127.0.0.1").String()
		localPort := cfg.MustGet(otaCtx, "ai.local_port", 12800).Int()
		resp = otaResponse(localHost, localPort)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func otaResponse(localHost string, localPort int) map[string]any {
	return map[string]any{
		"websocket": map[string]any{
			"url":     fmt.Sprintf("ws://%s:%d/xiaozhi/ws", localHost, localPort),
			"token":   "",
			"version": 3,
		},
	}
}
