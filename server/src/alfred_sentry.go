package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
)

type SentryManager struct {
	mu         sync.Mutex
	enabled    bool
	alertAloud bool
	lastAlert  time.Time
}

func NewSentryManager() *SentryManager {
	return &SentryManager{alertAloud: true}
}

var defaultSentry = NewSentryManager()

func (sm *SentryManager) Set(enabled bool, alertAloud *bool) (bool, bool) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.enabled = enabled
	if alertAloud != nil {
		sm.alertAloud = *alertAloud
	}
	return sm.enabled, sm.alertAloud
}

func (sm *SentryManager) State() (enabled bool, alertAloud bool, lastAlert time.Time) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	return sm.enabled, sm.alertAloud, sm.lastAlert
}

func (sm *SentryManager) AllowAlert(now time.Time, cooldown time.Duration) (bool, string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if !sm.enabled {
		return false, "sentry mode disabled"
	}
	if cooldown > 0 && !sm.lastAlert.IsZero() {
		if elapsed := now.Sub(sm.lastAlert); elapsed < cooldown {
			return false, fmt.Sprintf("sentry cooldown (%s remaining)", (cooldown - elapsed).Round(time.Second))
		}
	}
	sm.lastAlert = now
	return true, ""
}

func broadcastSentryMode(enabled bool) {
	activeSessionsMu.RLock()
	sessions := make([]*wsSession, 0, len(activeSessions))
	for _, s := range activeSessions {
		sessions = append(sessions, s)
	}
	activeSessionsMu.RUnlock()
	for _, s := range sessions {
		_ = s.sendJSON(map[string]any{"type": "sentry_mode", "enabled": enabled})
	}
}

func setSentryModeTool(args map[string]any) (string, error) {
	enabled, ok := args["enabled"].(bool)
	if !ok {
		return "error: enabled (boolean) required", nil
	}
	var aloudPtr *bool
	if v, ok := args["alert_aloud"].(bool); ok {
		aloudPtr = &v
	}
	en, aloud := defaultSentry.Set(enabled, aloudPtr)
	broadcastSentryMode(en)
	if en {
		return fmt.Sprintf("Sentry mode enabled (alert_aloud=%t). Alfred is now monitoring the desk.", aloud), nil
	}
	return "Sentry mode disabled. Standing down.", nil
}

// HandleSentry handles GET/POST /alfred/sentry
func HandleSentry(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodPost {
		var body struct {
			Enabled    *bool `json:"enabled"`
			AlertAloud *bool `json:"alert_aloud"`
		}
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &body); err != nil || body.Enabled == nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "enabled (boolean) required"})
			return
		}
		en, aloud := defaultSentry.Set(*body.Enabled, body.AlertAloud)
		broadcastSentryMode(en)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":      "ok",
			"enabled":     en,
			"alert_aloud": aloud,
		})
		return
	}
	en, aloud, last := defaultSentry.State()
	resp := map[string]any{
		"status":      "ok",
		"enabled":     en,
		"alert_aloud": aloud,
	}
	if !last.IsZero() {
		resp["last_alert"] = last.UTC().Format(time.RFC3339)
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *wsSession) syncSentryState() {
	if en, _, _ := defaultSentry.State(); en {
		_ = s.sendJSON(map[string]any{"type": "sentry_mode", "enabled": true})
	}
}

func (s *wsSession) handleSentryAlert(ctx context.Context, msg map[string]any) {
	trigger, _ := msg["trigger"].(string)
	if trigger == "" {
		trigger = "motion"
	}
	faces := 0
	if f, ok := msg["faces"].(float64); ok {
		faces = int(f)
	}

	cdSecs := g.Cfg().MustGet(gctx.New(), "ai.sentry_cooldown_seconds", 60).Int()
	if cdSecs < 0 {
		cdSecs = 0
	}
	ok, reason := defaultSentry.AllowAlert(time.Now(), time.Duration(cdSecs)*time.Second)
	if !ok {
		g.Log().Infof(ctx, "[SENTRY] alert (%s) skipped: %s", trigger, reason)
		return
	}

	// Wait briefly for the accompanying vision_frame from StackChan
	frame, hasFrame := defaultVisionCache.WaitNext(s.deviceID, 2000*time.Millisecond)
	if !hasFrame {
		frame, hasFrame = defaultVisionCache.Latest(s.deviceID, 8*time.Second, time.Now())
	}

	summary := fmt.Sprintf("Sentry detected %s near the desk (faces=%d).", trigger, faces)
	matchedFace := ""
	if hasFrame {
		if len(defaultFaceStore.List()) > 0 {
			if match, err := identifyFromFrame(frame.Base64Data, frame.MimeType); err == nil && match.MatchedName != "" {
				matchedFace = match.MatchedName
				if match.IsSir {
					summary = "Sentry spotted Sir (Alfie) at the desk."
				} else if !strings.EqualFold(match.MatchedName, "unknown") {
					summary = fmt.Sprintf("Sentry spotted %s (%s confidence) near the desk.", match.MatchedName, match.Confidence)
				} else {
					summary = "Sentry spotted an UNKNOWN person near the desk."
				}
			}
		}
		hint := "You are Alfred's security sentry. Describe what is happening in this desk camera snapshot in ONE crisp, factual sentence."
		if desc, err := geminiComposeWithImage(hint, "Describe who or what triggered the sentry alert.", frame.MimeType, frame.Base64Data); err == nil && desc != "" {
			if matchedFace != "" {
				summary = summary + " " + desc
			} else {
				summary = desc
			}
		}
	}

	_, alertAloud, _ := defaultSentry.State()
	if alertAloud {
		if pcm, err := geminiTTS("Excuse me. This desk is currently monitored for Sir."); err == nil {
			_ = s.speakPCM(pcm)
			_ = s.sendJSON(map[string]any{"type": "llm", "emotion": "angry"})
		}
	}

	// 1. Send to Grok Bot webhook (if configured)
	payload := map[string]any{
		"type":      "sentry_alert",
		"trigger":   trigger,
		"summary":   summary,
		"faces":     faces,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	}
	if err := postGrokBotWebhook(payload); err != nil {
		g.Log().Warningf(ctx, "[SENTRY] grok bot webhook error: %v", err)
	}

	// 2. Send Home Assistant mobile notification (notify.notify)
	if s.ha != nil {
		if _, err := s.ha.CallService("notify", "notify", "", map[string]any{
			"title":   "Alfred Sentry Alert",
			"message": summary,
		}); err != nil {
			g.Log().Warningf(ctx, "[SENTRY] HA notify.notify error: %v", err)
		}
	}
	g.Log().Infof(ctx, "[SENTRY] alert dispatched: %s", summary)
}

func postGrokBotWebhook(payload map[string]any) error {
	cfg := g.Cfg()
	ctx := gctx.New()
	url := strings.TrimSpace(cfg.MustGet(ctx, "ai.grok_bot_webhook_url", "").String())
	secret := strings.TrimSpace(cfg.MustGet(ctx, "ai.grok_bot_webhook_secret", "").String())
	return postGrokBotWebhookTo(url, secret, payload)
}

func postGrokBotWebhookTo(url, secret string, payload map[string]any) error {
	if url == "" || secret == "" {
		return fmt.Errorf("grok_bot_webhook_url or grok_bot_webhook_secret not configured")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("POST", url, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+secret)
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("webhook http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func callSmartAICompletion(baseURL, apiKey, model, question, extraCtx string) (string, error) {
	if strings.TrimSpace(apiKey) == "" {
		return "Smart AI fallback is not configured yet. Let Sir know he can add a free Groq API key (from console.groq.com) or an OpenAI API key in the Home Assistant add-on configuration under smart_ai_api_key.", nil
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.groq.com/openai/v1"
	}
	if strings.TrimSpace(model) == "" {
		model = "openai/gpt-oss-120b"
	}
	userMsg := question
	if strings.TrimSpace(extraCtx) != "" {
		userMsg = question + "\n\nContext: " + extraCtx
	}
	body := map[string]any{
		"model": model,
		"messages": []map[string]any{
			{"role": "system", "content": "You are a brilliant research assistant backing up Alfred, a concise British-butler desk robot. Answer accurately in plain spoken English (2-4 crisp sentences, no markdown formatting or bullet lists)."},
			{"role": "user", "content": userMsg},
		},
		"temperature": 0.4,
		"max_tokens":  300,
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", baseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respRaw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("smart_ai http %d: %s", resp.StatusCode, string(respRaw))
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respRaw, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("smart_ai: empty choices")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

func askSmartAITool(args map[string]any) (string, error) {
	question, _ := args["question"].(string)
	if strings.TrimSpace(question) == "" {
		return "error: question required", nil
	}
	extraCtx, _ := args["context"].(string)
	cfg := g.Cfg()
	ctx := gctx.New()
	baseURL := cfg.MustGet(ctx, "ai.smart_ai_base_url", "https://api.groq.com/openai/v1").String()
	apiKey := cfg.MustGet(ctx, "ai.smart_ai_api_key", "").String()
	model := cfg.MustGet(ctx, "ai.smart_ai_model", "openai/gpt-oss-120b").String()
	return callSmartAICompletion(baseURL, apiKey, model, question, extraCtx)
}

func talkToGrokBotTool(args map[string]any) (string, error) {
	message, _ := args["message"].(string)
	if strings.TrimSpace(message) == "" {
		return "error: message required", nil
	}
	includeCam, _ := args["include_camera_summary"].(bool)
	camCtx := ""
	if includeCam {
		if desc, err := lookNowTool(map[string]any{"question": "Briefly summarize what is visible at Alfie's desk."}); err == nil {
			camCtx = desc
		}
	}
	target := GetSelectedGrokBot()
	if tb, ok := args["target_bot"].(string); ok && strings.TrimSpace(tb) != "" {
		target = SetSelectedGrokBot(tb)
	}
	payload := map[string]any{
		"type":           "talk_to_grok_bot",
		"target_bot":     target.ID,
		"target_bot_id":  target.UUID,
		"target_bot_name": target.Name,
		"message":        message,
		"camera_context": camCtx,
		"timestamp":      time.Now().UTC().Format(time.RFC3339),
	}
	if err := postGrokBotWebhook(payload); err != nil {
		return "Could not reach Grok Bot (" + err.Error() + "). Let Sir know he can paste his Grok Bot webhook secret in Home Assistant add-on settings.", nil
	}
	return fmt.Sprintf("Paged %s (Grok Bot) successfully. Confirm to Sir: 'I've paged %s for you, Sir—your chat is ready.'", target.Name, target.Name), nil
}

func checkBearerAuth(authHeader, expectedSecret string) bool {
	expectedSecret = strings.TrimSpace(expectedSecret)
	if expectedSecret == "" {
		return false
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(authHeader, prefix) {
		return false
	}
	token := strings.TrimSpace(strings.TrimPrefix(authHeader, prefix))
	return token != "" && token == expectedSecret
}

// HandleSpeakFromGrok handles POST /alfred/speak-from-grok (authenticated via Bearer grok_bot_webhook_secret).
func HandleSpeakFromGrok(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "POST required"})
		return
	}
	secret := g.Cfg().MustGet(gctx.New(), "ai.grok_bot_webhook_secret", "").String()
	if !checkBearerAuth(r.Header.Get("Authorization"), secret) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "unauthorized"})
		return
	}
	var body struct {
		Text    string `json:"text"`
		Emotion string `json:"emotion"`
	}
	raw, _ := io.ReadAll(r.Body)
	if err := json.Unmarshal(raw, &body); err != nil || strings.TrimSpace(body.Text) == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "text required"})
		return
	}
	session := anyActiveSession()
	if session == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "no device connected"})
		return
	}
	pcm, err := geminiTTS(strings.TrimSpace(body.Text))
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "tts: " + err.Error()})
		return
	}
	_ = session.speakPCM(pcm)
	emo := strings.TrimSpace(body.Emotion)
	if emo == "" {
		emo = classifyEmotion(body.Text)
	}
	_ = session.sendJSON(map[string]any{"type": "llm", "emotion": emo})
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "emotion": emo})
}

type GrokBotInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	UUID string `json:"-"`
}

var grokBotCatalog = []GrokBotInfo{
	{ID: "alfred", Name: "Alfred", UUID: "c2c2bac5-0b50-44ba-b504-b23f7ce7a934"},
	{ID: "cameron", Name: "Cameron", UUID: "47f90038-3715-4f15-b81e-c4d7627a130d"},
	{ID: "finn_dyer", Name: "Finn Dyer", UUID: "7d1035e8-c72f-4add-b4df-68b693c0d5f4"},
}

var (
	selectedGrokBotMu sync.RWMutex
	selectedGrokBot   = "alfred"
)

func resolveGrokBot(nameOrID string) GrokBotInfo {
	q := strings.ToLower(strings.TrimSpace(nameOrID))
	for _, b := range grokBotCatalog {
		if q == b.ID || q == strings.ToLower(b.Name) || (q == "finn" && b.ID == "finn_dyer") {
			return b
		}
	}
	return grokBotCatalog[0]
}

func SetSelectedGrokBot(nameOrID string) GrokBotInfo {
	b := resolveGrokBot(nameOrID)
	selectedGrokBotMu.Lock()
	selectedGrokBot = b.ID
	selectedGrokBotMu.Unlock()
	return b
}

func GetSelectedGrokBot() GrokBotInfo {
	selectedGrokBotMu.RLock()
	id := selectedGrokBot
	selectedGrokBotMu.RUnlock()
	return resolveGrokBot(id)
}

func showGrokBotsTool(_ map[string]any) (string, error) {
	cur := GetSelectedGrokBot()
	bots := make([]map[string]string, 0, len(grokBotCatalog))
	for _, b := range grokBotCatalog {
		bots = append(bots, map[string]string{"id": b.ID, "name": b.Name})
	}
	if session := anyActiveSession(); session != nil {
		_ = session.sendJSON(map[string]any{
			"type":     "grok_bot_picker",
			"show":     true,
			"selected": cur.ID,
			"bots":     bots,
		})
	}
	return fmt.Sprintf("Displayed the Grok Bot picker on Alfred's screen (currently selected: %s). Invite Sir to tap Alfred, Cameron, or Finn Dyer on the screen, or name which one he'd like to speak with.", cur.Name), nil
}

func (s *wsSession) handleGrokBotSelected(ctx context.Context, msg map[string]any) {
	botID, _ := msg["bot_id"].(string)
	botName, _ := msg["bot_name"].(string)
	if botID == "" {
		botID = botName
	}
	chosen := SetSelectedGrokBot(botID)
	g.Log().Infof(ctx, "[GROK-PICKER] Sir selected Grok Bot: %s (%s)", chosen.Name, chosen.UUID)
}
