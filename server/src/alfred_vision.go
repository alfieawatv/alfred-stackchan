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

type VisionFrame struct {
	DeviceID   string
	MimeType   string
	Base64Data string
	CapturedAt time.Time
}

// VisionCache stores the latest JPEG frame received from each StackChan device
// and lets tools like look_now wait briefly for a fresh on-demand snapshot.
type VisionCache struct {
	mu      sync.Mutex
	frames  map[string]VisionFrame
	waiters map[string][]chan VisionFrame
}

func NewVisionCache() *VisionCache {
	return &VisionCache{
		frames:  make(map[string]VisionFrame),
		waiters: make(map[string][]chan VisionFrame),
	}
}

var defaultVisionCache = NewVisionCache()

func (vc *VisionCache) Put(deviceID, mimeType, b64 string, now time.Time) {
	if deviceID == "" {
		deviceID = "default"
	}
	if mimeType == "" {
		mimeType = "image/jpeg"
	}
	f := VisionFrame{
		DeviceID:   deviceID,
		MimeType:   mimeType,
		Base64Data: b64,
		CapturedAt: now,
	}
	vc.mu.Lock()
	vc.frames[deviceID] = f
	ws := vc.waiters[deviceID]
	delete(vc.waiters, deviceID)
	anyWs := vc.waiters["*"]
	delete(vc.waiters, "*")
	vc.mu.Unlock()

	for _, ch := range ws {
		select {
		case ch <- f:
		default:
		}
	}
	for _, ch := range anyWs {
		select {
		case ch <- f:
		default:
		}
	}
}

func (vc *VisionCache) Latest(deviceID string, maxAge time.Duration, now time.Time) (VisionFrame, bool) {
	vc.mu.Lock()
	defer vc.mu.Unlock()
	if deviceID != "" {
		if f, ok := vc.frames[deviceID]; ok && (maxAge <= 0 || now.Sub(f.CapturedAt) <= maxAge) {
			return f, true
		}
	}
	// Fallback: newest frame from any device
	var best VisionFrame
	found := false
	for _, f := range vc.frames {
		if maxAge > 0 && now.Sub(f.CapturedAt) > maxAge {
			continue
		}
		if !found || f.CapturedAt.After(best.CapturedAt) {
			best = f
			found = true
		}
	}
	return best, found
}

func (vc *VisionCache) WaitNext(deviceID string, timeout time.Duration) (VisionFrame, bool) {
	key := deviceID
	if key == "" {
		key = "*"
	}
	ch := make(chan VisionFrame, 1)
	vc.mu.Lock()
	vc.waiters[key] = append(vc.waiters[key], ch)
	vc.mu.Unlock()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case f := <-ch:
		return f, true
	case <-timer.C:
		return VisionFrame{}, false
	}
}

// HandWaveGuard enforces a short cooldown (default 15s) and quiet hours
// for proactive hand-wave responses.
type HandWaveGuard struct {
	mu       sync.Mutex
	lastWave time.Time
}

var defaultWaveGuard = &HandWaveGuard{}

func (hw *HandWaveGuard) Allow(now time.Time, cooldown time.Duration, quietStart, quietEnd string, force bool) (bool, string) {
	hw.mu.Lock()
	defer hw.mu.Unlock()
	if !force {
		if isQuietHour(now, quietStart, quietEnd) {
			return false, fmt.Sprintf("quiet hours (%s-%s)", quietStart, quietEnd)
		}
		if cooldown > 0 && !hw.lastWave.IsZero() {
			elapsed := now.Sub(hw.lastWave)
			if elapsed < cooldown {
				rem := (cooldown - elapsed).Round(time.Second)
				return false, fmt.Sprintf("wave cooldown (%s remaining)", rem)
			}
		}
	}
	hw.lastWave = now
	return true, ""
}

func waveGuardConfig() (cooldown time.Duration, quietStart, quietEnd, tz string) {
	cfg := g.Cfg()
	ctx := gctx.New()
	secs := cfg.MustGet(ctx, "ai.wave_cooldown_seconds", 15).Int()
	if secs < 0 {
		secs = 0
	}
	cooldown = time.Duration(secs) * time.Second
	quietStart = cfg.MustGet(ctx, "ai.quiet_hours_start", "23:00").String()
	quietEnd = cfg.MustGet(ctx, "ai.quiet_hours_end", "07:00").String()
	tz = cfg.MustGet(ctx, "ai.alfred_timezone", "Europe/London").String()
	return
}

// handleVisionFrame caches the JPEG frame and forwards it directly to Gemini Live
// if the active provider supports live image input.
func (s *wsSession) handleVisionFrame(ctx context.Context, msg map[string]any) {
	b64, _ := msg["data"].(string)
	if len(b64) < 64 {
		return
	}
	mime, _ := msg["mime"].(string)
	if mime == "" {
		mime = "image/jpeg"
	}
	now := time.Now()
	defaultVisionCache.Put(s.deviceID, mime, b64, now)
	defaultCameraHub.Publish(b64, now)

	if va, ok := s.rt.(VisionAware); ok {
		if err := va.SendImage(mime, b64); err != nil {
			g.Log().Debugf(ctx, "[VISION] device=%s live forward err: %v", s.deviceID, err)
		}
	}
}

// handleHandWave responds proactively when Alfie waves at StackChan without a wake word.
func (s *wsSession) handleHandWave(ctx context.Context, msg map[string]any) {
	side, _ := msg["side"].(string)
	if side == "" {
		side = "center"
	}
	cooldown, qs, qe, tz := waveGuardConfig()
	loc := loadLocationOrUTC(tz)
	now := time.Now().In(loc)

	ok, reason := defaultWaveGuard.Allow(now, cooldown, qs, qe, false)
	if !ok {
		g.Log().Infof(ctx, "[ALFRED] hand_wave (%s) skipped: %s", side, reason)
		return
	}

	// Wait briefly for the accompanying vision_frame from the StackChan camera
	frame, hasFrame := defaultVisionCache.WaitNext(s.deviceID, 600*time.Millisecond)
	if !hasFrame {
		frame, hasFrame = defaultVisionCache.Latest(s.deviceID, 5*time.Second, time.Now())
	}

	hint := "You are Alfred, Alfie's sharp, warm British-butler desk robot (Jarvis-meets-Alfred).\n" +
		"Alfie just waved or gestured at your camera to get your attention.\n" +
		"Rules:\n" +
		"- Address him as Sir.\n" +
		"- Reply in 1 very short, natural spoken sentence (under 15 words).\n" +
		"- If an image is attached and you clearly see an object he is holding up or a specific gesture, briefly acknowledge it; otherwise say something crisp like 'Yes, Sir? How may I help?' or 'At your service, Sir.'\n" +
		"- Reply ONLY with the spoken words."

	var text string
	var err error
	if hasFrame {
		text, err = geminiComposeWithImage(hint, fmt.Sprintf("Alfie waved on the %s side of your camera. Respond concisely as Alfred.", side), frame.MimeType, frame.Base64Data)
	} else {
		text, err = geminiCompose(hint, fmt.Sprintf("Alfie waved on the %s side of your camera. Respond concisely as Alfred.", side))
	}
	if err != nil {
		g.Log().Warningf(ctx, "[ALFRED] hand_wave compose error: %v", err)
		return
	}

	pcm, err := geminiTTS(text)
	if err != nil {
		g.Log().Warningf(ctx, "[ALFRED] hand_wave tts error: %v", err)
		return
	}
	if err := s.speakPCM(pcm); err != nil {
		g.Log().Warningf(ctx, "[ALFRED] hand_wave speak error: %v", err)
		return
	}
	_ = s.sendJSON(map[string]any{"type": "llm", "emotion": "happy"})
	g.Log().Infof(ctx, "[ALFRED] hand_wave (%s, vision=%t) replied: %q", side, hasFrame, text)
}

// lookNowTool requests a fresh snapshot from the StackChan camera (or uses a very recent
// cached frame) and describes objects / gestures / text visible to Alfred.
func lookNowTool(args map[string]any) (string, error) {
	question, _ := args["question"].(string)
	if strings.TrimSpace(question) == "" {
		question = "Identify any objects being held up, hand gestures, or notable items on the desk in 1-2 concise sentences."
	}

	session := anyActiveSession()
	deviceID := ""
	var frame VisionFrame
	hasFrame := false

	if session != nil {
		deviceID = session.deviceID
		_ = session.sendJSON(map[string]any{"type": "vision_request"})
		frame, hasFrame = defaultVisionCache.WaitNext(deviceID, 2500*time.Millisecond)
	}
	if !hasFrame {
		frame, hasFrame = defaultVisionCache.Latest(deviceID, 12*time.Second, time.Now())
	}
	if !hasFrame {
		return "No camera frame available from StackChan right now.", nil
	}

	hint := "You are Alfred's visual cortex. Describe clearly and concisely what is visible in the StackChan desk camera frame, focusing on objects held up, text/labels, and hand gestures."
	return geminiComposeWithImage(hint, question, frame.MimeType, frame.Base64Data)
}

func geminiComposeWithImage(sysHint, prompt, mimeType, b64Data string) (string, error) {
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
		"contents": []map[string]any{{
			"parts": []map[string]any{
				{"text": prompt},
				{"inlineData": map[string]any{
					"mimeType": mimeType,
					"data":     b64Data,
				}},
			},
		}},
		"generationConfig": map[string]any{
			"temperature":     0.6,
			"maxOutputTokens": 200,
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
		return "", fmt.Errorf("gemini vision http %d: %s", resp.StatusCode, string(respRaw))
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
		return "", fmt.Errorf("gemini vision: empty response")
	}
	return strings.TrimSpace(parsed.Candidates[0].Content.Parts[0].Text), nil
}
