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


## What's New in v1.4.0

### Home Assistant camera access (live stream + snapshot)

Alfred's server now re-serves the StackChan camera on port `12800`, so Home Assistant can show it:

1. In Home Assistant go to **Settings → Devices & services → Add integration → Generic Camera**.
2. **Still Image URL:** `http://<PI_5_IP>:12800/alfred/camera/snapshot.jpg`
3. **Stream Source URL:** `http://<PI_5_IP>:12800/alfred/camera/stream`
4. Leave username/password empty and choose **TCP** if asked for the transport. No authentication is needed on the LAN (same as `/alfred/health` and `/alfred/say`).

- `snapshot.jpg` returns `image/jpeg` with `Cache-Control: no-store`. If the latest frame is under 2 seconds old it is returned straight away; otherwise the server asks the StackChan for a fresh frame and waits up to 3 seconds, falling back to the most recent cached frame. If no frame exists it returns `503`.
- `stream` is an MJPEG stream (`multipart/x-mixed-replace; boundary=frame`) that works in Home Assistant and in any browser `<img>` tag. All viewers share one fan-out hub.
- **Viewer-aware streaming:** when the first viewer opens the stream, the server sends `{"type":"camera_stream","enabled":true,"fps":3}` to the StackChan, which then sends light QVGA JPEGs (quality ~26, max 16 KB, encoded in PSRAM on Core 1) about 3 times a second. When the last viewer closes the stream, the server immediately sends `{"type":"camera_stream","enabled":false}`. The StackChan also stops streaming by itself if the WebSocket disconnects, and the server re-sends the streaming state if the StackChan reconnects while someone is watching. Face tracking keeps running the whole time.

### Faster, snappier interface

- CPU clock raised from 160 MHz to 240 MHz (ESP32-S3 maximum).
- LVGL display task priority raised from 1 to 5, so audio codec tasks no longer starve screen redraws (still below the priority-8 microphone/wake-word task).
- Wi-Fi modem sleep disabled while idle (the robot is USB powered), removing up to ~300 ms of delay on incoming server messages such as glance cards, the Grok Bot picker and speech.
- Camera JPEG + base64 frames are now sent straight from the Core 1 vision task instead of being queued on the priority-10 main task that handles UI work.
- Glance overlay is drawn immediately on finger-up instead of being queued behind main-task work; Grok Bot picker taps are handled immediately on finger-up too.
- Touch polling stays at 20 ms and acts on finger-up, so short taps never wait for the 500 ms long-press threshold.
- The eye GIF animation is paused while the Glance card or Grok Bot picker covers the screen, and resumes afterwards.
- The eye GIF timer ticks every 20 ms instead of every 10 ms (eye frames are at least 40 ms apart), cutting wasted LVGL wake-ups.
- Checked and left as is: the LCD SPI clock was already 40 MHz, LVGL refresh is 33 ms, and no display lock is held during JPEG, base64 or network work.
