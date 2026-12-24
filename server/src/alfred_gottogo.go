package ai

import (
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

type GotToGoStatus struct {
	URL                 string
	IsDown              bool
	ConsecutiveFailures int
	LastHTTPStatus      int
	LastLatencyMs       int64
	LastChecked         time.Time
	LastError           string
}

type GotToGoMonitor struct {
	mu      sync.Mutex
	status  GotToGoStatus
	onDown  func(GotToGoStatus)
	onUp    func(GotToGoStatus)
	started bool
}

func NewGotToGoMonitor(targetURL string, onDown, onUp func(GotToGoStatus)) *GotToGoMonitor {
	if strings.TrimSpace(targetURL) == "" {
		targetURL = "https://www.got-to-go.co.uk"
	}
	return &GotToGoMonitor{
		status: GotToGoStatus{URL: targetURL},
		onDown: onDown,
		onUp:   onUp,
	}
}

var defaultGotToGo = NewGotToGoMonitor("https://www.got-to-go.co.uk", handleGotToGoDown, handleGotToGoRecovered)

func (m *GotToGoMonitor) CheckOnce(client *http.Client) GotToGoStatus {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	m.mu.Lock()
	targetURL := m.status.URL
	m.mu.Unlock()

	start := time.Now()
	req, _ := http.NewRequest("GET", targetURL, nil)
	req.Header.Set("User-Agent", "AlfredStackChan-Uptime/1.3")
	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()

	var ok bool
	var code int
	var errMsg string
	if err != nil {
		ok = false
		errMsg = err.Error()
	} else {
		code = resp.StatusCode
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		ok = code >= 200 && code < 400
		if !ok {
			errMsg = fmt.Sprintf("HTTP %d", code)
		}
	}

	var fireDown, fireUp bool
	var snap GotToGoStatus

	m.mu.Lock()
	m.status.LastChecked = time.Now().UTC()
	m.status.LastHTTPStatus = code
	m.status.LastLatencyMs = latency
	m.status.LastError = errMsg
	if ok {
		wasDown := m.status.IsDown
		m.status.ConsecutiveFailures = 0
		m.status.IsDown = false
		if wasDown {
			fireUp = true
		}
	} else {
		m.status.ConsecutiveFailures++
		if m.status.ConsecutiveFailures >= 2 && !m.status.IsDown {
			m.status.IsDown = true
			fireDown = true
		}
	}
	snap = m.status
	onDown := m.onDown
	onUp := m.onUp
	m.mu.Unlock()

	if fireDown && onDown != nil {
		onDown(snap)
	}
	if fireUp && onUp != nil {
		onUp(snap)
	}
	return snap
}

func (m *GotToGoMonitor) SummaryLine() string {
	m.mu.Lock()
	s := m.status
	m.mu.Unlock()
	if s.LastChecked.IsZero() {
		s = m.CheckOnce(nil)
	}
	if s.IsDown {
		return fmt.Sprintf("DOWN (%s, %d consecutive failures)", s.LastError, s.ConsecutiveFailures)
	}
	return fmt.Sprintf("Online (HTTP %d, %dms)", s.LastHTTPStatus, s.LastLatencyMs)
}

func StartGotToGoMonitor() {
	cfg := g.Cfg()
	ctx := gctx.New()
	targetURL := strings.TrimSpace(cfg.MustGet(ctx, "ai.gottogo_url", "https://www.got-to-go.co.uk").String())
	intervalMin := cfg.MustGet(ctx, "ai.gottogo_check_interval_minutes", 5).Int()
	if intervalMin <= 0 {
		return
	}

	defaultGotToGo.mu.Lock()
	if defaultGotToGo.started {
		defaultGotToGo.mu.Unlock()
		return
	}
	defaultGotToGo.started = true
	if targetURL != "" {
		defaultGotToGo.status.URL = targetURL
	}
	defaultGotToGo.mu.Unlock()

	go func() {
		time.Sleep(15 * time.Second)
		defaultGotToGo.CheckOnce(nil)
		ticker := time.NewTicker(time.Duration(intervalMin) * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			defaultGotToGo.CheckOnce(nil)
		}
	}()
}

func handleGotToGoDown(st GotToGoStatus) {
	msg := fmt.Sprintf("Got to Go (%s) appears to be down (%s).", st.URL, st.LastError)
	if session := anyActiveSession(); session != nil {
		if pcm, err := geminiTTS("Apologies for interrupting, Sir, but Got to Go appears to be down."); err == nil {
			_ = session.speakPCM(pcm)
			_ = session.sendJSON(map[string]any{"type": "llm", "emotion": "shocked"})
		}
		if session.ha != nil {
			_, _ = session.ha.CallService("notify", "notify", "", map[string]any{
				"title":   "Got to Go Down Alert",
				"message": msg,
			})
		}
	}
	_ = postGrokBotWebhook(map[string]any{
		"type":      "gottogo_down",
		"url":       st.URL,
		"error":     st.LastError,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

func handleGotToGoRecovered(st GotToGoStatus) {
	if session := anyActiveSession(); session != nil {
		if pcm, err := geminiTTS("Good news, Sir—Got to Go is back online and responding normally."); err == nil {
			_ = session.speakPCM(pcm)
			_ = session.sendJSON(map[string]any{"type": "llm", "emotion": "happy"})
		}
	}
}

func checkGotToGoTool(_ map[string]any) (string, error) {
	st := defaultGotToGo.CheckOnce(nil)
	if st.IsDown || (st.LastError != "") {
		return fmt.Sprintf("Got to Go (%s) returned an error: %s (latency %dms).", st.URL, st.LastError, st.LastLatencyMs), nil
	}
	return fmt.Sprintf("Got to Go (%s) is online and healthy — HTTP %d in %dms.", st.URL, st.LastHTTPStatus, st.LastLatencyMs), nil
}

// HandleGotToGoEvent handles POST /alfred/gottogo-event for milestone celebrations.
func HandleGotToGoEvent(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var body struct {
		Event   string `json:"event"`
		Message string `json:"message"`
	}
	raw, _ := io.ReadAll(r.Body)
	if err := json.Unmarshal(raw, &body); err != nil || strings.TrimSpace(body.Message) == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "message required"})
		return
	}
	session := anyActiveSession()
	if session == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "no device connected"})
		return
	}
	spoken, err := geminiCompose(alfredProactiveHint(), "GOT TO GO MILESTONE EVENT ("+body.Event+"):\n"+body.Message+"\nCelebrate briefly and warmly with Sir.")
	if err != nil {
		spoken = "Splendid news for Got to Go, Sir: " + body.Message
	}
	pcm, err := geminiTTS(spoken)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "tts: " + err.Error()})
		return
	}
	_ = session.speakPCM(pcm)
	_ = session.sendJSON(map[string]any{"type": "llm", "emotion": "loving"})
	sendGlanceCard(session, "Got to Go!", body.Message, 8)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "text": spoken})
}
