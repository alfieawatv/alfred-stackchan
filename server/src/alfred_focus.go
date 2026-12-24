package ai

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
)

type FocusManager struct {
	mu                  sync.Mutex
	active              bool
	endsAt              time.Time
	durationMin         int
	continuousDeskStart time.Time
	lastNudgeAt         time.Time
	onComplete          func()
	timer               *time.Timer
}

func NewFocusManager(onComplete func()) *FocusManager {
	return &FocusManager{onComplete: onComplete}
}

var defaultFocus = NewFocusManager(nil)

func init() {
	defaultFocus.onComplete = handleFocusComplete
}

func (fm *FocusManager) Start(minutes int, now time.Time) (int, time.Time) {
	if minutes <= 0 {
		minutes = 25
	}
	if minutes > 180 {
		minutes = 180
	}
	fm.mu.Lock()
	if fm.timer != nil {
		fm.timer.Stop()
	}
	fm.active = true
	fm.durationMin = minutes
	fm.endsAt = now.Add(time.Duration(minutes) * time.Minute)
	ends := fm.endsAt
	cb := fm.onComplete
	fm.timer = time.AfterFunc(time.Duration(minutes)*time.Minute, func() {
		fm.mu.Lock()
		stillActive := fm.active
		fm.active = false
		fm.endsAt = time.Time{}
		fm.timer = nil
		fm.mu.Unlock()
		if stillActive && cb != nil {
			cb()
		}
	})
	fm.mu.Unlock()
	return minutes, ends
}

func (fm *FocusManager) Stop() bool {
	fm.mu.Lock()
	was := fm.active
	fm.active = false
	fm.endsAt = time.Time{}
	if fm.timer != nil {
		fm.timer.Stop()
		fm.timer = nil
	}
	fm.mu.Unlock()
	return was
}

func (fm *FocusManager) IsActive() bool {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	return fm.active && (fm.endsAt.IsZero() || time.Now().Before(fm.endsAt))
}

func (fm *FocusManager) RemainingLabel(now time.Time) string {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	if !fm.active || now.After(fm.endsAt) {
		return ""
	}
	mins := int(math.Ceil(fm.endsAt.Sub(now).Minutes()))
	if mins < 1 {
		mins = 1
	}
	return fmt.Sprintf("Focus %dm", mins)
}

func (fm *FocusManager) StatusText(now time.Time) string {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	if !fm.active || now.After(fm.endsAt) {
		return "Focus Mode is currently off."
	}
	rem := int(math.Ceil(fm.endsAt.Sub(now).Minutes()))
	return fmt.Sprintf("Focus Mode is active — %d minute(s) remaining (ends at %s).", rem, fm.endsAt.Format("15:04"))
}

// ObserveDeskPresence tracks continuous sitting outside Focus Mode and returns true
// when a single gentle hydration/stretch nudge is due.
func (fm *FocusManager) ObserveDeskPresence(present bool, nudgeAfterMinutes int, now time.Time) bool {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	if !present {
		fm.continuousDeskStart = time.Time{}
		return false
	}
	if fm.continuousDeskStart.IsZero() {
		fm.continuousDeskStart = now
		return false
	}
	if nudgeAfterMinutes <= 0 || fm.active {
		return false
	}
	threshold := time.Duration(nudgeAfterMinutes) * time.Minute
	if now.Sub(fm.continuousDeskStart) < threshold {
		return false
	}
	if !fm.lastNudgeAt.IsZero() && now.Sub(fm.lastNudgeAt) < threshold {
		return false
	}
	fm.lastNudgeAt = now
	return true
}

func handleFocusComplete() {
	session := anyActiveSession()
	if session == nil {
		return
	}
	broadcastGlanceSync()
	if pcm, err := geminiTTS("Focus sprint complete, Sir—time for a quick stretch and some water."); err == nil {
		_ = session.speakPCM(pcm)
		_ = session.sendJSON(map[string]any{"type": "llm", "emotion": "happy"})
		sendGlanceCard(session, "Focus Complete!", "Time for a quick stretch & water.", 8)
	}
}

func startFocusModeTool(ha *haWSClient, args map[string]any) (string, error) {
	mins := 25
	if v, ok := args["minutes"].(float64); ok && v > 0 {
		mins = int(v)
	}
	actual, ends := defaultFocus.Start(mins, time.Now())

	if session := anyActiveSession(); session != nil {
		_ = session.sendJSON(map[string]any{"type": "llm", "emotion": "cool"})
		sendGlanceCard(session, fmt.Sprintf("Focus Mode: %dm", actual), "Ends at "+ends.Format("15:04"), 6)
	}
	broadcastGlanceSync()

	scene := strings.TrimSpace(g.Cfg().MustGet(gctx.New(), "ai.focus_scene", "").String())
	if scene != "" && ha != nil {
		_, _ = ha.CallService("scene", "turn_on", scene, nil)
	}
	return fmt.Sprintf("Focus Mode started for %d minutes (until %s). Non-urgent greetings suppressed.", actual, ends.Format("15:04")), nil
}

func stopFocusModeTool(_ map[string]any) (string, error) {
	was := defaultFocus.Stop()
	broadcastGlanceSync()
	if !was {
		return "Focus Mode was not active.", nil
	}
	return "Focus Mode stopped.", nil
}

func focusStatusTool(_ map[string]any) (string, error) {
	return defaultFocus.StatusText(time.Now()), nil
}
