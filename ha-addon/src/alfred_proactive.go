package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
)

var (
	activeSessions   = map[string]*wsSession{}
	activeSessionsMu sync.RWMutex
)

func registerSession(deviceID string, s *wsSession) {
	activeSessionsMu.Lock()
	activeSessions[deviceID] = s
	activeSessionsMu.Unlock()
}

func unregisterSession(deviceID string, s *wsSession) {
	activeSessionsMu.Lock()
	if cur, ok := activeSessions[deviceID]; ok && cur == s {
		delete(activeSessions, deviceID)
	}
	activeSessionsMu.Unlock()
}

func anyActiveSession() *wsSession {
	activeSessionsMu.RLock()
	defer activeSessionsMu.RUnlock()
	for _, s := range activeSessions {
		return s
	}
	return nil
}

func activeSessionCount() int {
	activeSessionsMu.RLock()
	defer activeSessionsMu.RUnlock()
	return len(activeSessions)
}

// DeskArrivalGuard enforces configurable cooldown + quiet hours for proactive
// desk-sit greetings so Alfred feels attentive rather than repetitive.
type DeskArrivalGuard struct {
	mu           sync.Mutex
	lastGreeting time.Time
}

var defaultArrivalGuard = &DeskArrivalGuard{}

// parseHHMM converts "HH:MM" into minutes since midnight.
func parseHHMM(s string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// isQuietHour checks whether localTime falls inside [quietStart, quietEnd).
// Supports both same-day ranges (e.g. 01:00-06:00) and midnight-wrapping ranges (e.g. 23:00-07:00).
func isQuietHour(localTime time.Time, quietStart, quietEnd string) bool {
	sMin, ok1 := parseHHMM(quietStart)
	eMin, ok2 := parseHHMM(quietEnd)
	if !ok1 || !ok2 || sMin == eMin {
		return false
	}
	cur := localTime.Hour()*60 + localTime.Minute()
	if sMin < eMin {
		return cur >= sMin && cur < eMin
	}
	// Wraps past midnight (e.g. 23:00 -> 07:00)
	return cur >= sMin || cur < eMin
}

// Allow checks quiet hours and cooldown. When allowed (or force==true), it
// records the greeting timestamp so concurrent triggers do not double-speak.
func (g *DeskArrivalGuard) Allow(now time.Time, cooldown time.Duration, quietStart, quietEnd string, force bool) (bool, string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !force {
		if isQuietHour(now, quietStart, quietEnd) {
			return false, fmt.Sprintf("quiet hours (%s-%s)", quietStart, quietEnd)
		}
		if cooldown > 0 && !g.lastGreeting.IsZero() {
			elapsed := now.Sub(g.lastGreeting)
			if elapsed < cooldown {
				rem := (cooldown - elapsed).Round(time.Second)
				return false, fmt.Sprintf("cooldown active (%s remaining)", rem)
			}
		}
	}
	g.lastGreeting = now
	return true, ""
}

func deskGuardConfig() (cooldown time.Duration, quietStart, quietEnd, tz string) {
	cfg := g.Cfg()
	ctx := gctx.New()
	mins := cfg.MustGet(ctx, "ai.desk_cooldown_minutes", 15).Int()
	if mins < 0 {
		mins = 0
	}
	cooldown = time.Duration(mins) * time.Minute
	quietStart = cfg.MustGet(ctx, "ai.quiet_hours_start", "23:00").String()
	quietEnd = cfg.MustGet(ctx, "ai.quiet_hours_end", "07:00").String()
	tz = cfg.MustGet(ctx, "ai.alfred_timezone", "Europe/London").String()
	return
}

// HandleHealth reports server status, connected StackChan count, and Alfred settings.
func HandleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	cd, qs, qe, tz := deskGuardConfig()
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":                "ok",
		"assistant":             "Alfred",
		"connected_devices":     activeSessionCount(),
		"memory_notes":          len(defaultMemStore.List()),
		"desk_cooldown_minutes": int(cd.Minutes()),
		"quiet_hours":           qs + "-" + qe,
		"timezone":              tz,
	})
}

// HandleSay handles both /alfred/say and /vinci/say (backward compatibility).
// GET or POST /alfred/say?occasion=Meeting+in+15+minutes
func HandleSay(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	occasion := r.URL.Query().Get("occasion")
	if occasion == "" && r.Method == http.MethodPost {
		var body struct {
			Occasion string `json:"occasion"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		occasion = body.Occasion
	}
	if len(occasion) > 600 {
		occasion = occasion[:600]
	}
	if occasion == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "occasion required"})
		return
	}

	session := anyActiveSession()
	if session == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "no device connected"})
		return
	}

	text, emo, samples, err := speakAlfredOccasion(session, occasion)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":      "ok",
		"text":        text,
		"emotion":     emo,
		"pcm_samples": samples,
	})
}

// HandleDeskArrival handles GET/POST /alfred/desk-arrival (from Home Assistant
// desk/PC sensors or external triggers). Enforces cooldown + quiet hours unless
// ?force=true is passed.
func HandleDeskArrival(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	source := r.URL.Query().Get("source")
	if source == "" {
		source = "home_assistant"
	}
	force := r.URL.Query().Get("force") == "true" || r.URL.Query().Get("force") == "1"

	session := anyActiveSession()
	if session == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "no device connected"})
		return
	}

	spoken, reason, text, emo, err := triggerDeskArrivalGreeting(session, source, force)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":         "ok",
		"spoken":         spoken,
		"skipped_reason": reason,
		"text":           text,
		"emotion":        emo,
	})
}

// handleDeskArrival is invoked when the StackChan firmware's camera detects
// Alfie sitting down at his desk after an idle gap and sends {"type":"desk_arrival"}.
func (s *wsSession) handleDeskArrival(ctx context.Context, msg map[string]any) {
	spoken, reason, text, emo, err := triggerDeskArrivalGreeting(s, "camera", false)
	if err != nil {
		g.Log().Warningf(ctx, "[ALFRED] desk_arrival error: %v", err)
		return
	}
	if !spoken {
		g.Log().Infof(ctx, "[ALFRED] desk_arrival skipped: %s", reason)
		return
	}
	g.Log().Infof(ctx, "[ALFRED] desk_arrival greeted (%s): %q", emo, text)
}

func triggerDeskArrivalGreeting(session *wsSession, source string, force bool) (spoken bool, skippedReason, text, emo string, err error) {
	cooldown, qs, qe, tz := deskGuardConfig()
	loc := loadLocationOrUTC(tz)
	now := time.Now().In(loc)

	ok, reason := defaultArrivalGuard.Allow(now, cooldown, qs, qe, force)
	if !ok {
		return false, reason, "", "", nil
	}

	liveCtx := buildLiveHAContext(session.ha, tz)
	memCtx := buildMemoryPromptSection()
	occasion := fmt.Sprintf("Alfie just sat down at his desk (detected via %s). Greet him warmly as Sir (you know his name is Alfie), offer one sharp, helpful educated guess or proactive offer based on the live context and notes (for example lights, heating, music, or what he might be working on), and invite him to chat if he needs anything.", source)

	promptData := "OCCASION:\n" + occasion + liveCtx + memCtx
	text, err = geminiCompose(alfredProactiveHint(), promptData)
	if err != nil {
		return false, "", "", "", fmt.Errorf("compose: %w", err)
	}

	emoCh := make(chan string, 1)
	go func() { emoCh <- classifyEmotion(text) }()

	pcm, err := geminiTTS(text)
	if err != nil {
		return false, "", "", "", fmt.Errorf("tts: %w", err)
	}
	if err := session.speakPCM(pcm); err != nil {
		return false, "", "", "", err
	}
	emo = <-emoCh
	if emo != "" {
		_ = session.sendJSON(map[string]any{"type": "llm", "emotion": emo})
	}
	return true, "", text, emo, nil
}

func speakAlfredOccasion(session *wsSession, occasion string) (string, string, int, error) {
	_, _, _, tz := deskGuardConfig()
	liveCtx := buildLiveHAContext(session.ha, tz)
	memCtx := buildMemoryPromptSection()
	text, err := geminiCompose(alfredProactiveHint(), "OCCASION:\n"+occasion+liveCtx+memCtx)
	if err != nil {
		return "", "", 0, fmt.Errorf("compose: %w", err)
	}
	emoCh := make(chan string, 1)
	go func() { emoCh <- classifyEmotion(text) }()

	pcm, err := geminiTTS(text)
	if err != nil {
		return "", "", 0, fmt.Errorf("tts: %w", err)
	}
	if err := session.speakPCM(pcm); err != nil {
		return "", "", 0, err
	}
	e := <-emoCh
	if e != "" {
		_ = session.sendJSON(map[string]any{"type": "llm", "emotion": e})
	}
	return text, e, len(pcm), nil
}

func HandleBriefing(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	session := anyActiveSession()
	if session == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "no device connected"})
		return
	}
	briefJSON, err := dailyBriefing(session.ha, nil)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
		return
	}
	text, err := composeBriefingText(briefJSON)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "compose: " + err.Error()})
		return
	}
	pcm, err := geminiTTS(text)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "tts: " + err.Error()})
		return
	}
	if err := session.speakPCM(pcm); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":      "ok",
		"text":        text,
		"pcm_samples": len(pcm),
	})
}

func HandlePush(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	text := r.URL.Query().Get("text")
	if text == "" && r.Method == http.MethodPost {
		var body struct {
			Text string `json:"text"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		text = body.Text
	}
	if text == "" {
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
	pcm, err := geminiTTS(text)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "tts: " + err.Error()})
		return
	}
	if err := session.speakPCM(pcm); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":      "ok",
		"text_length": len(text),
		"pcm_samples": len(pcm),
	})
}

func alfredProactiveHint() string {
	return "You are Alfred, Alfie's sharp, warm British-butler desk robot (Jarvis-meets-Alfred).\n" +
		"You are initiating a brief spoken remark to Alfie without being asked.\n" +
		"Rules:\n" +
		"- Maximum 2 short, natural spoken sentences.\n" +
		"- Address him naturally as Sir (classic Jarvis / British butler style; you know his name is Alfie). Warm, composed, concise, slightly witty — never robotic or wordy.\n" +
		"- Use the live context (time, lights, weather, desk/PC state, saved notes) to make one smart educated guess or helpful offer when relevant.\n" +
		"- No markdown, no quotes, no meta-commentary. Reply ONLY with the spoken words."
}

func geminiTTS(text string) ([]int16, error) {
	cfg := g.Cfg()
	ctx := gctx.New()
	apiKey := cfg.MustGet(ctx, "ai.gemini_api_key", "").String()
	if apiKey == "" {
		return nil, fmt.Errorf("gemini_api_key not configured")
	}
	voice := cfg.MustGet(ctx, "ai.push_voice", "Charon").String()
	stylePrefix := cfg.MustGet(ctx, "ai.push_style",
		"Read aloud in a warm, sharp, composed British butler tone — natural and concise: ").String()
	model := cfg.MustGet(ctx, "ai.push_tts_model", "gemini-2.5-flash-preview-tts").String()

	body := map[string]any{
		"contents": []map[string]any{
			{"parts": []map[string]any{{"text": stylePrefix + text}}},
		},
		"generationConfig": map[string]any{
			"responseModalities": []string{"AUDIO"},
			"speechConfig": map[string]any{
				"voiceConfig": map[string]any{
					"prebuiltVoiceConfig": map[string]any{
						"voiceName": voice,
					},
				},
			},
		},
	}
	raw, _ := json.Marshal(body)
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", model, apiKey)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respRaw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("tts http %d: %s", resp.StatusCode, string(respRaw))
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					InlineData struct {
						MimeType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respRaw, &parsed); err != nil {
		return nil, fmt.Errorf("tts parse: %w", err)
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return nil, fmt.Errorf("tts: no audio in response")
	}
	b64 := parsed.Candidates[0].Content.Parts[0].InlineData.Data
	pcmBytes, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, fmt.Errorf("tts base64: %w", err)
	}
	if len(pcmBytes)%2 != 0 {
		pcmBytes = pcmBytes[:len(pcmBytes)-1]
	}
	pcm := make([]int16, len(pcmBytes)/2)
	for i := range pcm {
		pcm[i] = int16(binary.LittleEndian.Uint16(pcmBytes[i*2 : i*2+2]))
	}
	return pcm, nil
}

func idleMood() string {
	if rand.Intn(3) != 0 {
		return ""
	}
	tz := g.Cfg().MustGet(gctx.New(), "ai.alfred_timezone", "Europe/London").String()
	loc := loadLocationOrUTC(tz)
	var pool []string
	switch h := time.Now().In(loc).Hour(); {
	case h >= 6 && h < 10:
		pool = []string{"confident", "neutral", "relaxed"}
	case h >= 10 && h < 17:
		pool = []string{"neutral", "thinking", "confident", "cool", "neutral"}
	case h >= 17 && h < 22:
		pool = []string{"relaxed", "cool", "neutral"}
	default:
		pool = []string{"sleepy", "relaxed"}
	}
	return pool[rand.Intn(len(pool))]
}

var validEmotions = map[string]bool{
	"neutral": true, "happy": true, "laughing": true, "funny": true,
	"silly": true, "sad": true, "crying": true, "angry": true,
	"surprised": true, "shocked": true, "thinking": true, "sleepy": true,
	"kissy": true, "loving": true, "winking": true, "confident": true,
	"cool": true, "embarrassed": true, "confused": true, "relaxed": true,
	"delicious": true,
}

func classifyEmotion(said string) string {
	hint := "Classify the emotional tone of this robot assistant's spoken sentence into ONE word from: neutral, happy, laughing, funny, silly, sad, crying, angry, surprised, shocked, thinking, sleepy, winking, confident, cool, embarrassed, confused, relaxed, delicious. Reply with ONLY that single lowercase word."
	res, err := geminiCompose(hint, said)
	if err != nil {
		return ""
	}
	word := strings.ToLower(strings.Trim(strings.Fields(res)[0], ".,!?:;'\""))
	if validEmotions[word] {
		return word
	}
	return "confident"
}

func alfredEmoteDue(before, after string) bool {
	return !strings.ContainsAny(before, ".!?") && strings.ContainsAny(after, ".!?")
}
