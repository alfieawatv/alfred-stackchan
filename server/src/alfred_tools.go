package ai

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
)

func extraGeminiTools() []map[string]any {
	return []map[string]any{
		{
			"functionDeclarations": []map[string]any{
				{
					"name":        "set_emotion",
					"description": "Set your visible facial expression on the StackChan screen. Call this whenever your tone shifts: 'confident' or 'cool' for sharp butler poise, 'happy' for warm greetings, 'thinking' when reasoning, 'winking' for dry wit, 'laughing' or 'funny' for humour, 'surprised' or 'shocked' for unexpected news, 'sad' for empathy, 'relaxed' when calm, 'sleepy' late at night, 'neutral' as default.",
					"parameters": map[string]any{
						"type": "OBJECT",
						"properties": map[string]any{
							"emotion": map[string]any{
								"type":        "STRING",
								"description": "One of: neutral, happy, laughing, funny, silly, sad, crying, angry, surprised, shocked, thinking, sleepy, kissy, loving, winking, confident, cool, embarrassed, confused, relaxed, delicious",
							},
						},
						"required": []string{"emotion"},
					},
				},
				{
					"name":        "remember_fact",
					"description": "Save a persistent memory about Alfie (routines, preferences, projects, people, schedules, ongoing notes) for future conversations. Use proactively whenever Alfie mentions something worth remembering — no need to ask permission.",
					"parameters": map[string]any{
						"type": "OBJECT",
						"properties": map[string]any{
							"category": map[string]any{
								"type":        "STRING",
								"description": "Short tag: 'routine', 'preference', 'project', 'schedule', 'home', 'personal', 'note'.",
							},
							"content": map[string]any{
								"type":        "STRING",
								"description": "Concise fact to remember in English.",
							},
						},
						"required": []string{"content"},
					},
				},
				{
					"name":        "forget_fact",
					"description": "Delete a saved memory by its 0-based index shown in square brackets in ALFRED'S NOTES ABOUT ALFIE.",
					"parameters": map[string]any{
						"type": "OBJECT",
						"properties": map[string]any{
							"index": map[string]any{
								"type":        "NUMBER",
								"description": "0-based index of the memory note to remove.",
							},
						},
						"required": []string{"index"},
					},
				},
				{
					"name":        "list_memories",
					"description": "List all currently saved memories about Alfie with their indexes.",
					"parameters": map[string]any{
						"type":       "OBJECT",
						"properties": map[string]any{},
					},
				},
				{
					"name":        "ha_get_calendar_events",
					"description": "Fetch upcoming events from a Home Assistant calendar entity.",
					"parameters": map[string]any{
						"type": "OBJECT",
						"properties": map[string]any{
							"entity_id": map[string]any{
								"type":        "STRING",
								"description": "Calendar entity_id (e.g. calendar.personal). Leave blank to check the first available calendar.",
							},
							"days": map[string]any{
								"type":        "NUMBER",
								"description": "How many days ahead to look (1-14, default 2).",
							},
						},
					},
				},
				{
					"name":        "morning_briefing",
					"description": "Call IMMEDIATELY whenever Alfie says 'Morning Alfred', 'Good morning Alfred', or 'Alfred, I'm awake'. Fetches local weather, all of today's Home Assistant calendar events, Got to Go uptime status, and saved reminders so Alfred can deliver a crisp 20-second Jarvis morning briefing.",
					"parameters": map[string]any{
						"type":       "OBJECT",
						"properties": map[string]any{},
					},
				},
				{
					"name":        "check_got_to_go",
					"description": "Check live uptime, HTTP status, and response time for Alfie's Got to Go app (https://www.got-to-go.co.uk).",
					"parameters": map[string]any{
						"type":       "OBJECT",
						"properties": map[string]any{},
					},
				},
				{
					"name":        "enroll_face",
					"description": "Capture a photo from Alfred's desk camera and memorise a person's face (e.g. 'Alfie' or a friend/family member's name).",
					"parameters": map[string]any{
						"type": "OBJECT",
						"properties": map[string]any{
							"name": map[string]any{
								"type":        "STRING",
								"description": "Name of the person to remember (e.g. 'Alfie', 'Sarah').",
							},
						},
						"required": []string{"name"},
					},
				},
				{
					"name":        "list_enrolled_faces",
					"description": "List all people whose faces Alfred has memorised.",
					"parameters": map[string]any{
						"type":       "OBJECT",
						"properties": map[string]any{},
					},
				},
				{
					"name":        "forget_face",
					"description": "Delete a memorised face by name.",
					"parameters": map[string]any{
						"type": "OBJECT",
						"properties": map[string]any{
							"name": map[string]any{
								"type":        "STRING",
								"description": "Name of the person to forget.",
							},
						},
						"required": []string{"name"},
					},
				},
				{
					"name":        "identify_person",
					"description": "Look through Alfred's desk camera and identify who is in front of the desk using enrolled reference faces.",
					"parameters": map[string]any{
						"type":       "OBJECT",
						"properties": map[string]any{},
					},
				},
				{
					"name":        "start_focus_mode",
					"description": "Start a Focus Mode sprint (default 25 minutes). Suppresses non-urgent greetings/waves, shows cool eyes, updates the StackChan screen timer, and announces when the sprint completes.",
					"parameters": map[string]any{
						"type": "OBJECT",
						"properties": map[string]any{
							"minutes": map[string]any{
								"type":        "NUMBER",
								"description": "Duration in minutes (default 25).",
							},
						},
					},
				},
				{
					"name":        "stop_focus_mode",
					"description": "Stop an active Focus Mode sprint early.",
					"parameters": map[string]any{
						"type":       "OBJECT",
						"properties": map[string]any{},
					},
				},
				{
					"name":        "focus_status",
					"description": "Check whether Focus Mode is active and how much time remains.",
					"parameters": map[string]any{
						"type":       "OBJECT",
						"properties": map[string]any{},
					},
				},
				{
					"name":        "daily_briefing",
					"description": "Gather a concise snapshot of today's weather, home state, upcoming calendar events, and saved notes so Alfred can brief Alfie.",
					"parameters": map[string]any{
						"type":       "OBJECT",
						"properties": map[string]any{},
					},
				},
				{
					"name":        "ask_smart_ai",
					"description": "Consult a smarter reasoning model (Groq / ChatGPT API) whenever you are unsure of an answer, need deep reasoning, coding, maths, or complex facts, or when Sir asks you to check with ChatGPT or Groq.",
					"parameters": map[string]any{
						"type": "OBJECT",
						"properties": map[string]any{
							"question": map[string]any{
								"type":        "STRING",
								"description": "The full question to ask the smarter model.",
							},
							"context": map[string]any{
								"type":        "STRING",
								"description": "Optional brief context from the conversation.",
							},
						},
						"required": []string{"question"},
					},
				},
				{
					"name":        "show_grok_bots",
					"description": "Display the touchscreen Grok Bot picker on Alfred's screen (Alfred, Cameron, Finn Dyer). Call this automatically whenever Sir says 'can I talk to Grok Bot', 'show my Grok Bots', or 'switch Grok Bot' without naming a specific bot.",
					"parameters": map[string]any{
						"type":       "OBJECT",
						"properties": map[string]any{},
					},
				},
				{
					"name":        "talk_to_grok_bot",
					"description": "Page Alfie's Grok Bot agent when Sir says 'can I talk to Grok Bot' or 'ask Grok Bot to...'. Sends his message directly to Grok Bot.",
					"parameters": map[string]any{
						"type": "OBJECT",
						"properties": map[string]any{
							"message": map[string]any{
								"type":        "STRING",
								"description": "What Sir wants to tell or ask Grok Bot.",
							},
							"target_bot": map[string]any{
								"type":        "STRING",
								"description": "Optional bot to page: 'alfred', 'cameron', or 'finn_dyer'. Defaults to whichever Grok Bot is currently selected.",
							},
							"include_camera_summary": map[string]any{
								"type":        "BOOLEAN",
								"description": "Set true if what is visible on the desk camera is relevant.",
							},
						},
						"required": []string{"message"},
					},
				},
				{
					"name":        "set_sentry_mode",
					"description": "Enable or disable Sentry Mode on Alfred. When enabled, Alfred watches the desk for faces or movement, reacts aloud if alert_aloud is true, and sends instant alerts to Grok Bot and Home Assistant mobile notifications.",
					"parameters": map[string]any{
						"type": "OBJECT",
						"properties": map[string]any{
							"enabled": map[string]any{
								"type":        "BOOLEAN",
								"description": "true to activate Sentry Mode, false to stand down.",
							},
							"alert_aloud": map[string]any{
								"type":        "BOOLEAN",
								"description": "Whether Alfred should also speak aloud when triggered (default true).",
							},
						},
						"required": []string{"enabled"},
					},
				},
				{
					"name":        "look_now",
					"description": "Look through Alfred's own built-in StackChan desk camera right now to identify objects Alfie is holding up, read text/labels, or inspect hand gestures on the desk.",
					"parameters": map[string]any{
						"type": "OBJECT",
						"properties": map[string]any{
							"question": map[string]any{
								"type":        "STRING",
								"description": "What to look for or identify (e.g. 'What object is Alfie holding up?').",
							},
						},
					},
				},
				{
					"name":        "analyze_camera",
					"description": "Fetch a snapshot from a Home Assistant camera entity and describe what is visible.",
					"parameters": map[string]any{
						"type": "OBJECT",
						"properties": map[string]any{
							"entity_id": map[string]any{
								"type":        "STRING",
								"description": "Camera entity_id from HOME ASSISTANT ENTITIES (e.g. camera.front_door).",
							},
							"question": map[string]any{
								"type":        "STRING",
								"description": "What to look for (default: describe what you see concisely).",
							},
						},
						"required": []string{"entity_id"},
					},
				},
				{
					"name":        "web_search",
					"description": "Search the live web for current news, facts, weather, or prices (requires optional TAVILY_API_KEY).",
					"parameters": map[string]any{
						"type": "OBJECT",
						"properties": map[string]any{
							"query": map[string]any{
								"type":        "STRING",
								"description": "Specific search query.",
							},
							"max_results": map[string]any{
								"type":        "NUMBER",
								"description": "Number of results (1-8, default 4).",
							},
						},
						"required": []string{"query"},
					},
				},
			},
		},
	}
}

func haRestBaseURL() string {
	wsURL := g.Cfg().MustGet(gctx.New(), "ai.ha_ws_url", "").String()
	wsURL = strings.TrimSpace(wsURL)
	if wsURL == "" {
		return ""
	}
	base := strings.TrimSuffix(wsURL, "/api/websocket")
	base = strings.Replace(base, "wss://", "https://", 1)
	base = strings.Replace(base, "ws://", "http://", 1)
	return strings.TrimRight(base, "/")
}

func getCalendarEvents(ha *haWSClient, args map[string]any) (string, error) {
	base := haRestBaseURL()
	token := g.Cfg().MustGet(gctx.New(), "ai.ha_mcp_token", "").String()
	if base == "" || token == "" {
		return "Home Assistant is not configured.", nil
	}
	entityID, _ := args["entity_id"].(string)
	if entityID == "" && ha != nil {
		if states, err := ha.GetStates(); err == nil {
			for _, st := range states {
				if eid, _ := st["entity_id"].(string); strings.HasPrefix(eid, "calendar.") {
					entityID = eid
					break
				}
			}
		}
	}
	if entityID == "" {
		return "No calendar entity found in Home Assistant.", nil
	}
	days := 2
	if d, ok := args["days"].(float64); ok && d >= 1 && d <= 14 {
		days = int(d)
	}
	now := time.Now().UTC()
	end := now.Add(time.Duration(days) * 24 * time.Hour)
	url := fmt.Sprintf("%s/api/calendars/%s?start=%s&end=%s",
		base, entityID, now.Format(time.RFC3339), end.Format(time.RFC3339))

	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return fmt.Sprintf("Calendar error (%d): %s", resp.StatusCode, string(raw)), nil
	}
	return string(raw), nil
}

func dailyBriefing(ha *haWSClient, _ map[string]any) (string, error) {
	tz := g.Cfg().MustGet(gctx.New(), "ai.alfred_timezone", "Europe/London").String()
	live := buildLiveHAContext(ha, tz)
	cal, _ := getCalendarEvents(ha, map[string]any{"days": float64(1)})
	mem := buildMemoryPromptSection()
	payload := map[string]any{
		"live_context": live,
		"calendar":     cal,
		"memories":     mem,
	}
	out, _ := json.Marshal(payload)
	return string(out), nil
}

func composeBriefingText(briefingJSON string) (string, error) {
	hint := "You are Alfred, Alfie's sharp, warm British-butler desk assistant (Jarvis-like).\n" +
		"Deliver a concise spoken briefing (maximum 4 short natural sentences) covering time/weather, anything notable at home, and upcoming calendar items.\n" +
		"Address Alfie naturally as Sir. No markdown, no bullet points, no filler. Reply ONLY with the spoken words."
	return geminiCompose(hint, briefingJSON)
}

func geminiCompose(sysHint, data string) (string, error) {
	cfg := g.Cfg()
	ctx := gctx.New()
	apiKey := cfg.MustGet(ctx, "ai.gemini_api_key", "").String()
	if apiKey == "" {
		return "", fmt.Errorf("gemini_api_key not configured")
	}
	model := cfg.MustGet(ctx, "ai.compose_model", "gemini-2.5-flash").String()
	body := map[string]any{
		"systemInstruction": map[string]any{
			"parts": []map[string]any{{"text": sysHint}},
		},
		"contents": []map[string]any{
			{"parts": []map[string]any{{"text": data}}},
		},
		"generationConfig": map[string]any{
			"temperature":     0.7,
			"maxOutputTokens": 240,
			"thinkingConfig":  map[string]any{"thinkingBudget": 0},
		},
	}
	raw, _ := json.Marshal(body)
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", model, apiKey)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respRaw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("gemini compose http %d: %s", resp.StatusCode, string(respRaw))
	}
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respRaw, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("gemini compose: empty response")
	}
	return strings.TrimSpace(parsed.Candidates[0].Content.Parts[0].Text), nil
}

func analyzeCamera(args map[string]any) (string, error) {
	entityID, _ := args["entity_id"].(string)
	if entityID == "" {
		return "error: entity_id required", nil
	}
	question, _ := args["question"].(string)
	if question == "" {
		question = "Describe what you see in 1-2 short sentences."
	}
	base := haRestBaseURL()
	token := g.Cfg().MustGet(gctx.New(), "ai.ha_mcp_token", "").String()
	apiKey := g.Cfg().MustGet(gctx.New(), "ai.gemini_api_key", "").String()
	if base == "" || token == "" || apiKey == "" {
		return "error: Home Assistant or Gemini API key not configured", nil
	}

	req, _ := http.NewRequest("GET", base+"/api/camera_proxy/"+entityID, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	imgBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || len(imgBytes) == 0 {
		return fmt.Sprintf("camera proxy error (%d)", resp.StatusCode), nil
	}

	body := map[string]any{
		"contents": []map[string]any{{
			"parts": []map[string]any{
				{"text": question},
				{"inlineData": map[string]any{
					"mimeType": "image/jpeg",
					"data":     base64.StdEncoding.EncodeToString(imgBytes),
				}},
			},
		}},
		"generationConfig": map[string]any{"maxOutputTokens": 180},
	}
	raw, _ := json.Marshal(body)
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/gemini-2.5-flash:generateContent?key=%s", apiKey)
	gReq, _ := http.NewRequest("POST", url, bytes.NewReader(raw))
	gReq.Header.Set("Content-Type", "application/json")
	gResp, err := client.Do(gReq)
	if err != nil {
		return "", err
	}
	defer gResp.Body.Close()
	gRaw, _ := io.ReadAll(gResp.Body)
	if gResp.StatusCode != 200 {
		return fmt.Sprintf("vision http %d", gResp.StatusCode), nil
	}
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(gRaw, &parsed); err != nil || len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "Could not interpret camera image.", nil
	}
	return strings.TrimSpace(parsed.Candidates[0].Content.Parts[0].Text), nil
}

func webSearch(args map[string]any) (string, error) {
	apiKey := g.Cfg().MustGet(gctx.New(), "ai.tavily_api_key", "").String()
	if apiKey == "" {
		return "Web search is disabled (TAVILY_API_KEY not set).", nil
	}
	query, _ := args["query"].(string)
	if query == "" {
		return "error: query required", nil
	}
	maxRes := 4
	if n, ok := args["max_results"].(float64); ok && n >= 1 && n <= 8 {
		maxRes = int(n)
	}
	payload, _ := json.Marshal(map[string]any{
		"api_key":        apiKey,
		"query":          query,
		"max_results":    maxRes,
		"include_answer": true,
	})
	req, _ := http.NewRequest("POST", "https://api.tavily.com/search", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return fmt.Sprintf("web search http %d", resp.StatusCode), nil
	}
	return string(raw), nil
}
