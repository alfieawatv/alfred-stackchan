# Alfred StackChan Home Assistant Add-on

Turns your M5Stack StackChan (CoreS3) into **Alfred** — a Jarvis-meets-British-butler desk robot powered by Google's free-tier Gemini Live API and integrated directly with Home Assistant.

## Setup
1. Get a free Google Gemini API key from [Google AI Studio](https://aistudio.google.com/apikey) (no credit card required).
2. Create a Home Assistant Long-Lived Access Token (**Profile -> Security -> Long-Lived Access Tokens**).
3. In this add-on's **Configuration** tab, paste:
   - gemini_api_key
   - ha_mcp_token
   - local_host (your Raspberry Pi 5's LAN IP, e.g. 192.168.1.50)
4. Start the add-on and check http://<PI_IP>:12800/alfred/health.
5. Point your flashed StackChan's OTA URL to http://<PI_IP>:12800/xiaozhi/ota/.

## Proactive Endpoints
- GET /alfred/desk-arrival — Desk-sit greeting with educated guess (respects cooldown & quiet hours; add ?force=true to test anytime)
- GET /alfred/say?occasion=... (also /vinci/say) — Alfred phrases and speaks a contextual remark
- GET /alfred/briefing — Full spoken daily briefing
- GET /alfred/health — Connection status & memory count

## v1.1.0 Highlights
- Addresses you naturally as **Sir** (Jarvis / British butler style).
- **Hand-wave detection:** Responds proactively when you wave at StackChan (configurable `wave_cooldown_seconds`, default `15`, respects quiet hours).
- **Live object & gesture vision:** Streams QVGA camera snapshots into Gemini Live during conversation and supports the `look_now` tool.

## v1.2.0 Highlights
- **Wake word "Alfred" / "Hey Alfred"** (ESP-SR English MultiNet 7 `mn7_en` in the new firmware).
- **Smart AI fallback (`ask_smart_ai`):** Optional `smart_ai_api_key` (free Groq key at console.groq.com or OpenAI API key).
- **Grok Bot integration (`talk_to_grok_bot`):** Optional `grok_bot_webhook_secret` (URL pre-filled).
- **Sentry Mode:** Say *"Sentry mode"* / *"Stand down"* or call `POST /alfred/sentry`. Alerts both Grok Bot and Home Assistant `notify.notify`.


## What's New in v1.3.0

1. **Morning Routine ("Morning Alfred" / "Alfred, I'm awake")** — Immediately calls `morning_briefing`: checks Home Assistant `weather.*` (falling back to free `wttr.in` using `weather_location`, default `London, UK`), fetches today's events from all Home Assistant `calendar.*` entities (`Europe/London`), includes Got to Go uptime status and saved reminders, and delivers a crisp ~20-second Jarvis morning briefing.
2. **Got to Go Live Desk Companion** — Background monitor checks `gottogo_url` (`https://www.got-to-go.co.uk`) every `gottogo_check_interval_minutes` (default `5`). On 2 consecutive failures, Alfred alerts you aloud with `shocked` eyes and notifies Grok Bot + Home Assistant `notify.notify`; announces recovery with `happy` eyes. Includes `check_got_to_go` voice tool and `POST /alfred/gottogo-event` milestone webhook.
3. **True Face Recognition on the Pi 5** — Zero extra ESP32 SRAM! Reference photos live in `/data/faces/` and are matched via Gemini Vision (`gemini-2.5-flash`, $0 free tier). Voice tools: `enroll_face(name)`, `list_enrolled_faces()`, `forget_face(name)`, `identify_person()`. Hooked into desk arrival and Sentry Mode.
4. **Two-Way Grok Bot Voice Relay** — `POST /alfred/speak-from-grok` (authenticated via `Authorization: Bearer <grok_bot_webhook_secret>`) lets Grok Bot speak directly through Alfred's speaker with a chosen emotion.
5. **Focus & Desk Coach** — Voice tools `start_focus_mode(minutes?)` (default 25), `stop_focus_mode()`, `focus_status()`. Suppresses non-urgent greetings/waves, shows `cool` eyes, optionally activates HA `focus_scene`, updates the screen timer, and announces completion. Continuous desk-sitting coach gives one gentle stretch/hydration nudge after `desk_nudge_minutes` (default `120`, `0` to disable, respecting quiet hours).
6. **Music & Room-Mood Sync** — Polls Home Assistant `media_player.*` every 10s (`music_sync_enabled: true`); when music is playing and Alfred is idle, performs a gentle rhythmic head bob that stops immediately when you speak or wave.
7. **Tap-to-Glance Screen Modes** — Short-tapping the CoreS3 touchscreen while idle shows a 6-second **Glance Card** overlay (time, date, local weather, active focus timer), then returns to Alfred's animated cyan eyes (hold ≥500ms or tap while talking to toggle chat).
8. **Touchscreen Grok Bot Picker** — Saying *"Alfred, can I talk to Grok Bot"*, *"Show my Grok Bots"*, or *"Switch Grok Bot"* replaces Alfred's eyes with a full-screen 320×240 picker showing flash-const 64×64 avatar cards for **Alfred**, **Cameron**, and **Finn Dyer**. Tapping any card selects that bot on the server (including `target_bot` and `target_bot_id` in webhook payloads), shows `Connected: <Name>`, and returns to eyes.
