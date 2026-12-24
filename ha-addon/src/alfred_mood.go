package ai

import (
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
)

type MusicMoodTracker struct {
	mu      sync.Mutex
	playing bool
	started bool
}

var defaultMusicMood = &MusicMoodTracker{}

// UpdateState updates the playing state and returns true if it changed.
func (t *MusicMoodTracker) UpdateState(nowPlaying bool) (changed bool, playing bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.playing == nowPlaying {
		return false, t.playing
	}
	t.playing = nowPlaying
	return true, t.playing
}

func (t *MusicMoodTracker) IsPlaying() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.playing
}

func anyMediaPlayerPlaying(states []map[string]any) bool {
	for _, st := range states {
		eid, _ := st["entity_id"].(string)
		stateStr, _ := st["state"].(string)
		if strings.HasPrefix(eid, "media_player.") && stateStr == "playing" {
			return true
		}
	}
	return false
}

func StartMoodAndGlanceLoops() {
	defaultMusicMood.mu.Lock()
	if defaultMusicMood.started {
		defaultMusicMood.mu.Unlock()
		return
	}
	defaultMusicMood.started = true
	defaultMusicMood.mu.Unlock()

	// 1. Music mood poller (every 10s)
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if !g.Cfg().MustGet(gctx.New(), "ai.music_sync_enabled", true).Bool() {
				continue
			}
			session := anyActiveSession()
			if session == nil || session.ha == nil {
				continue
			}
			states, err := session.ha.GetStates()
			if err != nil {
				continue
			}
			playing := anyMediaPlayerPlaying(states)
			if changed, isNow := defaultMusicMood.UpdateState(playing); changed {
				broadcastJSONToDevices(map[string]any{
					"type":    "music_mood",
					"playing": isNow,
				})
			}
		}
	}()

	// 2. Glance sync + continuous desk-coach ticker (every 60s)
	go func() {
		time.Sleep(5 * time.Second)
		broadcastGlanceSync()
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			broadcastGlanceSync()
			checkDeskCoachNudge()
		}
	}()
}

func broadcastJSONToDevices(payload map[string]any) {
	activeSessionsMu.RLock()
	list := make([]*wsSession, 0, len(activeSessions))
	for _, s := range activeSessions {
		list = append(list, s)
	}
	activeSessionsMu.RUnlock()
	for _, s := range list {
		_ = s.sendJSON(payload)
	}
}

var (
	cachedWeatherMu   sync.Mutex
	cachedWeatherStr  string
	cachedWeatherTime time.Time
)

func getCachedWeatherShort(ha *haWSClient) string {
	cachedWeatherMu.Lock()
	if time.Since(cachedWeatherTime) < 15*time.Minute && cachedWeatherStr != "" {
		w := cachedWeatherStr
		cachedWeatherMu.Unlock()
		return w
	}
	cachedWeatherMu.Unlock()

	w := fetchWeatherShort(ha)
	cachedWeatherMu.Lock()
	if w != "" {
		cachedWeatherStr = w
		cachedWeatherTime = time.Now()
	}
	res := cachedWeatherStr
	cachedWeatherMu.Unlock()
	return res
}

func broadcastGlanceSync() {
	session := anyActiveSession()
	if session == nil {
		return
	}
	tz := g.Cfg().MustGet(gctx.New(), "ai.alfred_timezone", "Europe/London").String()
	loc := loadLocationOrUTC(tz)
	now := time.Now().In(loc)
	weather := getCachedWeatherShort(session.ha)
	timerStr := defaultFocus.RemainingLabel(now)

	broadcastJSONToDevices(map[string]any{
		"type":    "glance_sync",
		"time":    now.Format("15:04"),
		"date":    now.Format("Mon 02 Jan"),
		"weather": weather,
		"timer":   timerStr,
	})
}

func sendGlanceCard(session *wsSession, title, body string, seconds int) {
	if session == nil {
		return
	}
	if seconds <= 0 {
		seconds = 6
	}
	_ = session.sendJSON(map[string]any{
		"type":    "glance_card",
		"title":   title,
		"body":    body,
		"seconds": seconds,
	})
}

func checkDeskCoachNudge() {
	nudgeMin := g.Cfg().MustGet(gctx.New(), "ai.desk_nudge_minutes", 120).Int()
	if nudgeMin <= 0 {
		return
	}
	session := anyActiveSession()
	if session == nil || session.ha == nil {
		return
	}
	tz := g.Cfg().MustGet(gctx.New(), "ai.alfred_timezone", "Europe/London").String()
	_, qStart, qEnd, _ := deskGuardConfig()
	if isQuietHour(time.Now().In(loadLocationOrUTC(tz)), qStart, qEnd) {
		return
	}
	present := isDeskCurrentlyOccupied(session.ha)
	if defaultFocus.ObserveDeskPresence(present, nudgeMin, time.Now()) {
		if pcm, err := geminiTTS("Pardon the interruption, Sir—you've been at your desk for a couple of hours. Perhaps a quick stretch and some water?"); err == nil {
			_ = session.speakPCM(pcm)
			_ = session.sendJSON(map[string]any{"type": "llm", "emotion": "caring"})
			sendGlanceCard(session, "Desk Coach", "Time for a quick stretch & water, Sir.", 8)
		}
	}
}

func isDeskCurrentlyOccupied(ha *haWSClient) bool {
	if ha == nil {
		return false
	}
	states, err := ha.GetStates()
	if err != nil {
		return false
	}
	for _, st := range states {
		eid, _ := st["entity_id"].(string)
		stateStr, _ := st["state"].(string)
		if strings.HasPrefix(eid, "binary_sensor.") &&
			(strings.Contains(eid, "desk") || strings.Contains(eid, "presence") || strings.Contains(eid, "occupancy")) &&
			stateStr == "on" {
			return true
		}
	}
	return false
}
