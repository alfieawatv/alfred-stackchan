package ai

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSentryManagerCooldownAndToggle(t *testing.T) {
	sm := NewSentryManager()
	now := time.Date(2026, 12, 24, 22, 0, 0, 0, time.UTC)

	// Disabled by default
	if ok, reason := sm.AllowAlert(now, 60*time.Second); ok || !strings.Contains(reason, "disabled") {
		t.Fatalf("expected disabled block, got ok=%v reason=%q", ok, reason)
	}

	// Enable
	aloud := true
	en, al := sm.Set(true, &aloud)
	if !en || !al {
		t.Fatalf("expected enabled=true alertAloud=true")
	}

	// First alert allowed
	if ok, reason := sm.AllowAlert(now, 60*time.Second); !ok || reason != "" {
		t.Fatalf("expected first alert allowed, got ok=%v reason=%q", ok, reason)
	}

	// Within 60s cooldown -> blocked
	if ok, reason := sm.AllowAlert(now.Add(20*time.Second), 60*time.Second); ok || !strings.Contains(reason, "cooldown") {
		t.Fatalf("expected cooldown block, got ok=%v reason=%q", ok, reason)
	}

	// After 61s -> allowed
	if ok, reason := sm.AllowAlert(now.Add(61*time.Second), 60*time.Second); !ok || reason != "" {
		t.Fatalf("expected alert allowed after cooldown, got ok=%v reason=%q", ok, reason)
	}
}

func TestAskSmartAIMockAndMissingKey(t *testing.T) {
	// Missing API key returns friendly guidance
	msg, err := callSmartAICompletion("https://api.groq.com/openai/v1", "", "openai/gpt-oss-120b", "What is quantum tunneling?", "")
	if err != nil || !strings.Contains(msg, "smart_ai_api_key") {
		t.Fatalf("expected friendly missing-key note, got msg=%q err=%v", msg, err)
	}

	// Mock OpenAI-compatible server
	var gotAuth, gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotModel, _ = req["model"].(string)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Quantum tunneling is when a particle crosses an energy barrier it classically could not."}}]}`))
	}))
	defer srv.Close()

	ans, err := callSmartAICompletion(srv.URL, "test-key-123", "openai/gpt-oss-120b", "Explain quantum tunneling", "brief")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotAuth != "Bearer test-key-123" || gotModel != "openai/gpt-oss-120b" {
		t.Fatalf("unexpected auth=%q model=%q", gotAuth, gotModel)
	}
	if !strings.Contains(ans, "Quantum tunneling") {
		t.Fatalf("unexpected answer: %q", ans)
	}
}

func TestGrokBotWebhookDispatch(t *testing.T) {
	var gotAuth, gotType, gotMessage string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotType, _ = body["type"].(string)
		gotMessage, _ = body["message"].(string)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	err := postGrokBotWebhookTo(srv.URL, "sec-xyz", map[string]any{
		"type":    "talk_to_grok_bot",
		"message": "Sir wants to discuss his project",
	})
	if err != nil {
		t.Fatalf("unexpected webhook error: %v", err)
	}
	if gotAuth != "Bearer sec-xyz" || gotType != "talk_to_grok_bot" || !strings.Contains(gotMessage, "project") {
		t.Fatalf("unexpected webhook payload: auth=%q type=%q msg=%q", gotAuth, gotType, gotMessage)
	}
}
