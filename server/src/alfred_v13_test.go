package ai

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMorningBriefingFormatting(t *testing.T) {
	wttrSample := []byte(`{"current_condition":[{"temp_C":"11","weatherDesc":[{"value":"Partly cloudy"}]}]}`)
	gotWeather := parseWttrJSON(wttrSample)
	if gotWeather != "11°C Partly cloudy" {
		t.Fatalf("unexpected weather parse: %q", gotWeather)
	}

	now := time.Date(2026, 12, 24, 8, 15, 0, 0, time.UTC)
	out := formatMorningBriefingData(
		now,
		gotWeather,
		[]string{"09:30: Maths revision", "14:00: Got to Go release"},
		[]MemoryNote{{Content: "Push v1.3.0 to GitHub"}},
		"Online (HTTP 200, 120ms)",
	)
	for _, want := range []string{"11°C Partly cloudy", "09:30: Maths revision", "Got to Go release", "Push v1.3.0 to GitHub", "Online (HTTP 200, 120ms)", "Sir"} {
		if !strings.Contains(out, want) {
			t.Fatalf("morning briefing missing %q in:\n%s", want, out)
		}
	}
}

func TestGotToGoTwoFailuresAndRecovery(t *testing.T) {
	statusCode := 503
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(statusCode)
	}))
	defer srv.Close()

	downCalls := 0
	upCalls := 0
	mon := NewGotToGoMonitor(srv.URL, func(GotToGoStatus) { downCalls++ }, func(GotToGoStatus) { upCalls++ })

	// First failure: should NOT alert yet (avoid transient blip)
	st1 := mon.CheckOnce(srv.Client())
	if st1.IsDown || downCalls != 0 {
		t.Fatalf("expected no alert on 1st failure, got isDown=%v downCalls=%d", st1.IsDown, downCalls)
	}

	// Second consecutive failure: MUST alert once
	st2 := mon.CheckOnce(srv.Client())
	if !st2.IsDown || downCalls != 1 {
		t.Fatalf("expected alert on 2nd failure, got isDown=%v downCalls=%d", st2.IsDown, downCalls)
	}

	// Third consecutive failure: should NOT double-alert
	mon.CheckOnce(srv.Client())
	if downCalls != 1 {
		t.Fatalf("expected single down alert, got %d", downCalls)
	}

	// Recovery: MUST trigger recovery callback
	statusCode = 200
	st4 := mon.CheckOnce(srv.Client())
	if st4.IsDown || upCalls != 1 {
		t.Fatalf("expected recovery alert, got isDown=%v upCalls=%d", st4.IsDown, upCalls)
	}
}

func TestFaceStoreEnrollListForget(t *testing.T) {
	store := NewFaceStore(t.TempDir())
	entry, err := store.Enroll("Alfie", []byte{0xff, 0xd8, 0xff, 0xd9})
	if err != nil {
		t.Fatalf("Enroll failed: %v", err)
	}
	if entry.Slug != "alfie" || !isSirName(entry.Name) {
		t.Fatalf("unexpected entry: %+v", entry)
	}
	_, err = store.Enroll("Sarah", []byte{0xff, 0xd8, 0xff, 0xd9})
	if err != nil {
		t.Fatalf("Enroll Sarah failed: %v", err)
	}
	list := store.List()
	if len(list) != 2 {
		t.Fatalf("expected 2 enrolled faces, got %d", len(list))
	}
	b64, err := store.ReadPhotoBase64(entry)
	if err != nil || b64 == "" {
		t.Fatalf("expected valid base64 photo, err=%v", err)
	}
	removed, err := store.Forget("Sarah")
	if err != nil || !removed {
		t.Fatalf("Forget Sarah failed: removed=%v err=%v", removed, err)
	}
	if len(store.List()) != 1 {
		t.Fatalf("expected 1 face remaining")
	}
}

func TestSpeakFromGrokAuthCheck(t *testing.T) {
	if checkBearerAuth("Bearer secret123", "secret123") != true {
		t.Fatalf("expected matching bearer token to pass")
	}
	if checkBearerAuth("Bearer wrong", "secret123") != false {
		t.Fatalf("expected mismatched bearer token to fail")
	}
	if checkBearerAuth("", "secret123") != false {
		t.Fatalf("expected missing bearer token to fail")
	}
	if checkBearerAuth("Bearer anything", "") != false {
		t.Fatalf("expected empty configured secret to reject")
	}
}

func TestFocusModeSprintAndSuppression(t *testing.T) {
	fm := NewFocusManager(nil)
	now := time.Now()
	if fm.IsActive() {
		t.Fatalf("expected focus mode off initially")
	}
	mins, _ := fm.Start(25, now)
	if mins != 25 || !fm.IsActive() {
		t.Fatalf("expected focus mode active for 25m")
	}
	if lbl := fm.RemainingLabel(now.Add(5 * time.Minute)); lbl != "Focus 20m" {
		t.Fatalf("unexpected remaining label: %q", lbl)
	}
	// Desk coach must stay suppressed while focus mode is active
	if fm.ObserveDeskPresence(true, 120, now) {
		t.Fatalf("unexpected immediate nudge")
	}
	if fm.ObserveDeskPresence(true, 120, now.Add(130*time.Minute)) {
		t.Fatalf("expected desk coach suppressed during focus mode")
	}
	if !fm.Stop() || fm.IsActive() {
		t.Fatalf("expected focus mode stopped")
	}
	// Outside focus mode, 125m continuous sitting triggers one nudge
	if !fm.ObserveDeskPresence(true, 120, now.Add(130*time.Minute)) {
		t.Fatalf("expected desk coach nudge after 120m outside focus mode")
	}
	// Should not immediately re-nudge
	if fm.ObserveDeskPresence(true, 120, now.Add(135*time.Minute)) {
		t.Fatalf("expected no duplicate desk coach nudge")
	}
}

func TestMusicMoodTransitions(t *testing.T) {
	tr := &MusicMoodTracker{}
	if ch, p := tr.UpdateState(false); ch || p {
		t.Fatalf("expected no change on initial false")
	}
	if ch, p := tr.UpdateState(true); !ch || !p {
		t.Fatalf("expected transition to playing=true")
	}
	if ch, p := tr.UpdateState(true); ch || !p {
		t.Fatalf("expected no change when still playing")
	}
	if ch, p := tr.UpdateState(false); !ch || p {
		t.Fatalf("expected transition to playing=false")
	}

	statesPlaying := []map[string]any{
		{"entity_id": "light.desk", "state": "on"},
		{"entity_id": "media_player.bedroom_speaker", "state": "playing"},
	}
	if !anyMediaPlayerPlaying(statesPlaying) {
		t.Fatalf("expected media_player playing detected")
	}
	statesPaused := []map[string]any{
		{"entity_id": "media_player.bedroom_speaker", "state": "paused"},
	}
	if anyMediaPlayerPlaying(statesPaused) {
		t.Fatalf("expected paused media_player not playing")
	}
}

func TestGrokBotPickerSelection(t *testing.T) {
	b := SetSelectedGrokBot("cameron")
	if b.ID != "cameron" || b.UUID != "47f90038-3715-4f15-b81e-c4d7627a130d" {
		t.Fatalf("unexpected cameron resolution: %+v", b)
	}
	b = SetSelectedGrokBot("Finn Dyer")
	if b.ID != "finn_dyer" || b.UUID != "7d1035e8-c72f-4add-b4df-68b693c0d5f4" {
		t.Fatalf("unexpected finn_dyer resolution: %+v", b)
	}
	if got := GetSelectedGrokBot(); got.ID != "finn_dyer" {
		t.Fatalf("expected persisted selection finn_dyer, got %+v", got)
	}
	b = SetSelectedGrokBot("alfred")
	if b.UUID != "c2c2bac5-0b50-44ba-b504-b23f7ce7a934" {
		t.Fatalf("unexpected alfred uuid: %+v", b)
	}
}
