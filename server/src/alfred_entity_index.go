package ai

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

type haRegistryArea struct {
	AreaID string `json:"area_id"`
	Name   string `json:"name"`
}

type haRegistryEntity struct {
	EntityID   string   `json:"entity_id"`
	AreaID     string   `json:"area_id"`
	DeviceID   string   `json:"device_id"`
	DisabledBy string   `json:"disabled_by"`
	Aliases    []string `json:"aliases"`
}

func (c *haWSClient) getDeviceRegistry() ([]map[string]any, error) {
	raw, err := c.send(map[string]any{"type": "config/device_registry/list"})
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	return out, json.Unmarshal(raw, &out)
}

var indexableDomains = map[string]bool{
	"light": true, "switch": true, "cover": true, "climate": true,
	"media_player": true, "fan": true, "vacuum": true, "lock": true,
	"scene": true, "script": true, "camera": true, "calendar": true,
	"weather": true, "person": true, "input_boolean": true,
}

func virtualAreaFromID(entityID string) string {
	idx := strings.IndexByte(entityID, '.')
	if idx < 0 {
		return ""
	}
	obj := entityID[idx+1:]
	switch {
	case strings.HasPrefix(obj, "office") || strings.HasPrefix(obj, "desk") || strings.HasPrefix(obj, "study"):
		return "Office / Desk"
	case strings.HasPrefix(obj, "bedroom"):
		return "Bedroom"
	case strings.HasPrefix(obj, "living"):
		return "Living Room"
	case strings.HasPrefix(obj, "kitchen"):
		return "Kitchen"
	case strings.HasPrefix(obj, "hallway") || strings.HasPrefix(obj, "entrance"):
		return "Hallway"
	case strings.HasPrefix(obj, "garden") || strings.HasPrefix(obj, "patio"):
		return "Garden"
	default:
		return ""
	}
}

func buildHAEntityIndex(ha *haWSClient) string {
	if ha == nil {
		return ""
	}
	states, err := ha.GetStates()
	if err != nil || len(states) == 0 {
		return ""
	}

	areaNames := map[string]string{}
	if areas, err := ha.GetAreas(); err == nil {
		for _, a := range areas {
			id, _ := a["area_id"].(string)
			name, _ := a["name"].(string)
			if id != "" && name != "" {
				areaNames[id] = name
			}
		}
	}

	deviceArea := map[string]string{}
	if devs, err := ha.getDeviceRegistry(); err == nil {
		for _, d := range devs {
			id, _ := d["id"].(string)
			aid, _ := d["area_id"].(string)
			if id != "" && aid != "" {
				deviceArea[id] = aid
			}
		}
	}

	entityArea := map[string]string{}
	entityAliases := map[string][]string{}
	disabled := map[string]bool{}
	if ents, err := ha.GetEntityRegistry(); err == nil {
		for _, e := range ents {
			eid, _ := e["entity_id"].(string)
			if eid == "" {
				continue
			}
			if db, _ := e["disabled_by"].(string); db != "" {
				disabled[eid] = true
				continue
			}
			aid, _ := e["area_id"].(string)
			devID, _ := e["device_id"].(string)
			if aid == "" && devID != "" {
				aid = deviceArea[devID]
			}
			if aid != "" {
				entityArea[eid] = areaNames[aid]
			}
			if rawAl, ok := e["aliases"].([]any); ok && len(rawAl) > 0 {
				for _, a := range rawAl {
					if s, ok := a.(string); ok && s != "" {
						entityAliases[eid] = append(entityAliases[eid], s)
					}
				}
			}
		}
	}

	byArea := map[string][]string{}
	for _, st := range states {
		eid, _ := st["entity_id"].(string)
		if eid == "" || disabled[eid] {
			continue
		}
		stateStr, _ := st["state"].(string)
		if stateStr == "unavailable" {
			continue
		}
		dot := strings.IndexByte(eid, '.')
		if dot < 0 {
			continue
		}
		dom := eid[:dot]
		attrs, _ := st["attributes"].(map[string]any)
		if !indexableDomains[dom] {
			if dom == "sensor" {
				dc, _ := attrs["device_class"].(string)
				if dc != "temperature" && dc != "humidity" && dc != "power" {
					continue
				}
			} else {
				continue
			}
		}

		fname, _ := attrs["friendly_name"].(string)
		area := entityArea[eid]
		if area == "" {
			area = virtualAreaFromID(eid)
		}
		if area == "" {
			area = "Other"
		}
		entry := eid
		if fname != "" && !strings.EqualFold(fname, eid) {
			entry += " (" + fname + ")"
		}
		if aliases := entityAliases[eid]; len(aliases) > 0 {
			entry += " [" + strings.Join(aliases, ", ") + "]"
		}
		byArea[area] = append(byArea[area], entry)
	}

	if len(byArea) == 0 {
		return ""
	}
	areas := make([]string, 0, len(byArea))
	for a := range byArea {
		areas = append(areas, a)
	}
	sort.Strings(areas)

	var b strings.Builder
	b.WriteString("\n\n=== HOME ASSISTANT ENTITIES ===\n")
	b.WriteString("Use these exact entity_ids when calling Home Assistant tools:\n")
	total := 0
	for _, a := range areas {
		items := byArea[a]
		sort.Strings(items)
		fmt.Fprintf(&b, "\n[%s]\n", a)
		for _, item := range items {
			if total >= 250 {
				b.WriteString("... (truncated)\n")
				break
			}
			b.WriteString("- " + item + "\n")
			total++
		}
		if total >= 250 {
			break
		}
	}
	b.WriteString("=== END ENTITIES ===")
	return b.String()
}

func buildLiveHAContext(ha *haWSClient, tzName string) string {
	loc := loadLocationOrUTC(tzName)
	now := time.Now().In(loc)

	var b strings.Builder
	fmt.Fprintf(&b, "\n\n=== LIVE CONTEXT (%s) ===\n", now.Format("Monday 02 Jan 2006, 15:04 MST"))
	fmt.Fprintf(&b, "Time of day: %s\n", partOfDay(now.Hour()))

	if ha == nil {
		b.WriteString("Home Assistant: not connected\n=== END LIVE CONTEXT ===")
		return b.String()
	}

	states, err := ha.GetStates()
	if err != nil || len(states) == 0 {
		b.WriteString("Home Assistant: no live states available\n=== END LIVE CONTEXT ===")
		return b.String()
	}

	var weatherLines, lightsOn, mediaPlaying, climateLines, peopleHome, deskLines []string
	for _, st := range states {
		eid, _ := st["entity_id"].(string)
		stateStr, _ := st["state"].(string)
		if eid == "" || stateStr == "unavailable" || stateStr == "unknown" {
			continue
		}
		attrs, _ := st["attributes"].(map[string]any)
		fname, _ := attrs["friendly_name"].(string)
		if fname == "" {
			fname = eid
		}
		lower := strings.ToLower(eid + " " + fname)

		switch {
		case strings.HasPrefix(eid, "weather."):
			temp := attrs["temperature"]
			unit, _ := attrs["temperature_unit"].(string)
			if temp != nil {
				weatherLines = append(weatherLines, fmt.Sprintf("%s: %s, %v%s", fname, stateStr, temp, unit))
			} else {
				weatherLines = append(weatherLines, fmt.Sprintf("%s: %s", fname, stateStr))
			}
		case strings.HasPrefix(eid, "light.") && stateStr == "on":
			lightsOn = append(lightsOn, fname)
		case strings.HasPrefix(eid, "media_player.") && (stateStr == "playing" || stateStr == "paused"):
			title, _ := attrs["media_title"].(string)
			if title != "" {
				mediaPlaying = append(mediaPlaying, fmt.Sprintf("%s (%s: %s)", fname, stateStr, title))
			} else {
				mediaPlaying = append(mediaPlaying, fmt.Sprintf("%s (%s)", fname, stateStr))
			}
		case strings.HasPrefix(eid, "climate."):
			cur := attrs["current_temperature"]
			tgt := attrs["temperature"]
			climateLines = append(climateLines, fmt.Sprintf("%s: %s (now %v, target %v)", fname, stateStr, cur, tgt))
		case strings.HasPrefix(eid, "person."):
			peopleHome = append(peopleHome, fmt.Sprintf("%s=%s", fname, stateStr))
		case (strings.Contains(lower, "desk") || strings.Contains(lower, "office") || strings.Contains(lower, "pc") || strings.Contains(lower, "computer")) &&
			(strings.HasPrefix(eid, "binary_sensor.") || strings.HasPrefix(eid, "switch.") || strings.HasPrefix(eid, "sensor.")):
			if len(deskLines) < 8 {
				unit, _ := attrs["unit_of_measurement"].(string)
				deskLines = append(deskLines, fmt.Sprintf("%s=%s%s", fname, stateStr, unit))
			}
		}
	}

	if len(weatherLines) > 0 {
		b.WriteString("Weather: " + strings.Join(weatherLines, "; ") + "\n")
	}
	if len(peopleHome) > 0 {
		b.WriteString("People: " + strings.Join(peopleHome, ", ") + "\n")
	}
	if len(lightsOn) > 0 {
		if len(lightsOn) > 10 {
			lightsOn = append(lightsOn[:10], fmt.Sprintf("+%d more", len(lightsOn)-10))
		}
		b.WriteString("Lights ON: " + strings.Join(lightsOn, ", ") + "\n")
	} else {
		b.WriteString("Lights ON: none\n")
	}
	if len(mediaPlaying) > 0 {
		b.WriteString("Media: " + strings.Join(mediaPlaying, "; ") + "\n")
	}
	if len(climateLines) > 0 {
		b.WriteString("Climate: " + strings.Join(climateLines, "; ") + "\n")
	}
	if len(deskLines) > 0 {
		b.WriteString("Desk/Office: " + strings.Join(deskLines, ", ") + "\n")
	}
	b.WriteString("=== END LIVE CONTEXT ===")
	return b.String()
}

func partOfDay(hour int) string {
	switch {
	case hour >= 5 && hour < 12:
		return "morning"
	case hour >= 12 && hour < 17:
		return "afternoon"
	case hour >= 17 && hour < 21:
		return "evening"
	default:
		return "night"
	}
}

func loadLocationOrUTC(tz string) *time.Location {
	if strings.TrimSpace(tz) == "" {
		tz = "Europe/London"
	}
	if loc, err := time.LoadLocation(tz); err == nil {
		return loc
	}
	return time.UTC
}
