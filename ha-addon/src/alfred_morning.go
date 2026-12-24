package ai

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
)

// fetchWeatherShort returns a compact weather string (e.g. "11°C Partly cloudy")
// checking Home Assistant weather.* first, then falling back to free wttr.in.
func fetchWeatherShort(ha *haWSClient) string {
	if ha != nil {
		if states, err := ha.GetStates(); err == nil {
			for _, st := range states {
				eid, _ := st["entity_id"].(string)
				stateStr, _ := st["state"].(string)
				if strings.HasPrefix(eid, "weather.") && stateStr != "" && stateStr != "unavailable" && stateStr != "unknown" {
					attrs, _ := st["attributes"].(map[string]any)
					temp := attrs["temperature"]
					unit, _ := attrs["temperature_unit"].(string)
					if unit == "" {
						unit = "°C"
					}
					if temp != nil {
						return fmt.Sprintf("%v%s %s", temp, unit, stateStr)
					}
					return stateStr
				}
			}
		}
	}

	loc := strings.TrimSpace(g.Cfg().MustGet(gctx.New(), "ai.weather_location", "London, UK").String())
	if loc == "" {
		loc = "London, UK"
	}
	return fetchWttrSummary(loc)
}

func fetchWttrSummary(location string) string {
	endpoint := fmt.Sprintf("https://wttr.in/%s?format=j1", url.PathEscape(location))
	client := &http.Client{Timeout: 8 * time.Second}
	req, _ := http.NewRequest("GET", endpoint, nil)
	req.Header.Set("User-Agent", "AlfredStackChan/1.3")
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return ""
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	return parseWttrJSON(raw)
}

func parseWttrJSON(raw []byte) string {
	var parsed struct {
		CurrentCondition []struct {
			TempC       string `json:"temp_C"`
			FeelsLikeC  string `json:"FeelsLikeC"`
			WeatherDesc []struct {
				Value string `json:"value"`
			} `json:"weatherDesc"`
		} `json:"current_condition"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.CurrentCondition) == 0 {
		return ""
	}
	cc := parsed.CurrentCondition[0]
	desc := ""
	if len(cc.WeatherDesc) > 0 {
		desc = strings.TrimSpace(cc.WeatherDesc[0].Value)
	}
	if cc.TempC != "" && desc != "" {
		return fmt.Sprintf("%s°C %s", cc.TempC, desc)
	}
	if cc.TempC != "" {
		return cc.TempC + "°C"
	}
	return desc
}

// fetchTodayCalendarEvents queries ALL Home Assistant calendar.* entities for today.
func fetchTodayCalendarEvents(ha *haWSClient, tzName string) []string {
	base := haRestBaseURL()
	token := g.Cfg().MustGet(gctx.New(), "ai.ha_mcp_token", "").String()
	if base == "" || token == "" || ha == nil {
		return nil
	}
	states, err := ha.GetStates()
	if err != nil {
		return nil
	}
	var calIDs []string
	for _, st := range states {
		if eid, _ := st["entity_id"].(string); strings.HasPrefix(eid, "calendar.") {
			calIDs = append(calIDs, eid)
		}
	}
	if len(calIDs) == 0 {
		return nil
	}

	loc := loadLocationOrUTC(tzName)
	now := time.Now().In(loc)
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	endOfDay := startOfDay.Add(24 * time.Hour)

	client := &http.Client{Timeout: 10 * time.Second}
	var events []string
	for _, cid := range calIDs {
		u := fmt.Sprintf("%s/api/calendars/%s?start=%s&end=%s",
			base, cid, url.QueryEscape(startOfDay.Format(time.RFC3339)), url.QueryEscape(endOfDay.Format(time.RFC3339)))
		req, _ := http.NewRequest("GET", u, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			continue
		}
		var items []struct {
			Summary string `json:"summary"`
			Start   struct {
				DateTime string `json:"dateTime"`
				Date     string `json:"date"`
			} `json:"start"`
		}
		if json.Unmarshal(raw, &items) == nil {
			for _, it := range items {
				if strings.TrimSpace(it.Summary) == "" {
					continue
				}
				when := "All day"
				if it.Start.DateTime != "" {
					if t, err := time.Parse(time.RFC3339, it.Start.DateTime); err == nil {
						when = t.In(loc).Format("15:04")
					}
				}
				events = append(events, fmt.Sprintf("%s: %s", when, strings.TrimSpace(it.Summary)))
			}
		}
	}
	return events
}

func formatMorningBriefingData(now time.Time, weather string, events []string, memories []MemoryNote, gtgStatus string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Morning briefing for Sir (%s):\n", now.Format("Monday 02 January, 15:04"))
	if weather != "" {
		fmt.Fprintf(&b, "- Local weather: %s\n", weather)
	} else {
		b.WriteString("- Local weather: unavailable\n")
	}
	if len(events) > 0 {
		fmt.Fprintf(&b, "- Today's schedule (%d items): %s\n", len(events), strings.Join(events, "; "))
	} else {
		b.WriteString("- Today's schedule: completely clear on calendar\n")
	}
	if gtgStatus != "" {
		fmt.Fprintf(&b, "- Got to Go status: %s\n", gtgStatus)
	}
	if len(memories) > 0 {
		maxN := 5
		if len(memories) < maxN {
			maxN = len(memories)
		}
		var notes []string
		for _, n := range memories[len(memories)-maxN:] {
			notes = append(notes, n.Content)
		}
		fmt.Fprintf(&b, "- Recent saved reminders/notes: %s\n", strings.Join(notes, "; "))
	}
	b.WriteString("Deliver this as a crisp, warm ~20-second Jarvis morning briefing addressing him as Sir.")
	return b.String()
}

func morningBriefingTool(ha *haWSClient, _ map[string]any) (string, error) {
	tz := g.Cfg().MustGet(gctx.New(), "ai.alfred_timezone", "Europe/London").String()
	loc := loadLocationOrUTC(tz)
	now := time.Now().In(loc)
	weather := fetchWeatherShort(ha)
	events := fetchTodayCalendarEvents(ha, tz)
	memories := defaultMemStore.List()
	gtg := defaultGotToGo.SummaryLine()

	// Also push a glance card to StackChan screen
	if session := anyActiveSession(); session != nil {
		body := weather
		if len(events) > 0 {
			body += " | " + events[0]
		}
		sendGlanceCard(session, "Good Morning, Sir", body, 8)
	}
	return formatMorningBriefingData(now, weather, events, memories, gtg), nil
}

