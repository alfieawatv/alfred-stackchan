# Alfred — Jarvis-Like Desk Robot for M5Stack StackChan + Raspberry Pi 5

A complete, **$0/month** (Google Gemini Live free tier) upgrade kit that turns your **M5Stack StackChan (CoreS3, K151)** and **Raspberry Pi 5 (Home Assistant)** into **Alfred**:

- **Real-time face tracking & smooth head motion:** Follows you smoothly with both Feetech SCS0009 servos and 21 animated eye expressions.
- **Proactive desk-arrival conversations:** Detects when you sit down at your desk (via StackChan's built-in camera OR a Home Assistant PC/desk sensor) and greets you by name with a context-aware educated guess — with a configurable **15-minute cooldown** and **23:00–07:00 quiet hours**.
- **Full Home Assistant control + live context:** Reads your live HA states (time of day, weather, lights, climate, media, desk/PC sensors) so Alfred makes genuinely smart suggestions and controls any device on command.
- **Persistent memory:** Remembers your routines, preferences, and notes across conversations in `data/alfred_memory.json` (`remember_fact`, `forget_fact`, `list_memories`).
- **Hand-wave & gesture detection:** Wave at StackChan's camera (no wake word needed) — Alfred glances over and replies warmly ("Yes, Sir?").
- **Real-time object & gesture vision:** Streams low-bandwidth QVGA snapshots during conversation (and on demand via `look_now`) directly into Gemini Live so Alfred can identify objects you hold up and read labels.
- **Warm, sharp British-butler persona ("Sir"):** Powered by Google's **Gemini Live API** (`Charon` voice, $0 free tier, no credit card needed) — addresses you naturally as **Sir**.

---

- **Smart AI fallback (`ask_smart_ai`):** Escalates tough reasoning, coding, or complex factual questions to **Groq** ($0 free tier, `openai/gpt-oss-120b`) or OpenAI's ChatGPT API.
- **Grok Bot integration (`talk_to_grok_bot`):** Say *"Alfred, can I talk to Grok Bot"* or *"Ask Grok Bot to..."* to page your Grok Bot agent directly.
- **Sentry Mode (`set_sentry_mode`):** Say *"Sentry mode"* and Alfred scans the desk, reacts aloud if someone approaches, snapshots the camera, and instantly alerts both **Grok Bot** and **Home Assistant mobile notifications**.

## Hardware & Wake Word Notes

- **Target hardware:** M5Stack StackChan (CoreS3, K151, 16MB flash, two Feetech SCS0009 servos).
- **Active hardware wake word:** **`"Alfred"`** and **`"Hey Alfred"`** (ESP-SR English MultiNet 7 `mn7_en` custom wake word with `flite_g2p` phonemizer on Core 0).
- **Desk-arrival detection:** The StackChan camera requires **5 consecutive face frames (~1 second)** after **>= 30 seconds of absence** before sending a `desk_arrival` event over WebSocket so someone walking past won't trigger a false greeting. The Pi 5 server then applies the full **15-minute cooldown** and **23:00–07:00 quiet hours** before Alfred speaks.

---

## Step 0 — Back Up Your Factory Firmware

Plug your StackChan into your computer via USB-C. Before flashing anything, save a full 16MB backup so you can always restore stock firmware later (or use M5Burner):

```bash
pip install esptool
esptool --chip esp32s3 --baud 460800 read-flash 0x0 0x1000000 factory-backup-16mb.bin
```

*(Our `flash.sh` and `flash.bat` scripts automatically run this backup for you on first run!)*

---

## Step 1 — Flash the Alfred Firmware over USB-C

A pre-compiled merged image is already included at:
`firmware/bin/alfred-stackchan-cores3-merged.bin`

### Option A: One-command script (macOS / Linux)
```bash
./flash.sh
```

### Option B: Windows
Double-click `flash.bat` (requires Python + `pip install esptool`).

### Option C: Browser WebSerial (no Python needed)
1. Open [Adafruit ESPTool](https://adafruit.github.io/Adafruit_WebSerial_ESPTool/) in Chrome or Edge.
2. Click **Connect** and select your StackChan USB-C port.
3. Set offset to **`0x0`**, choose `firmware/bin/alfred-stackchan-cores3-merged.bin`, and click **Program**.

---

## Step 2 — Get Your Free Gemini API Key & Home Assistant Token

1. **Google Gemini API Key ($0, no credit card):**
   - Go to [Google AI Studio — API Keys](https://aistudio.google.com/apikey)
   - Sign in with Google -> click **Create API key** -> copy it.
2. **Home Assistant Long-Lived Access Token:**
   - Open Home Assistant -> click your **Profile** (bottom-left) -> **Security** tab -> **Long-Lived Access Tokens** -> **Create Token** (name it `Alfred`) -> copy it.

---

## Step 3 — Deploy Alfred on Your Raspberry Pi 5

### Option A: Home Assistant OS Add-on (Recommended if running HAOS on Pi 5)
1. Copy the `ha-addon/` folder to `/addons/alfred_stackchan` on your Pi 5 (via Samba/SSH), **or** push this kit to a GitHub repo and add its URL under **Settings -> Add-ons -> Add-on Store -> Repositories**.
2. Install **Alfred StackChan Server** -> open the **Configuration** tab -> paste:
   - `gemini_api_key`
   - `ha_mcp_token`
   - `local_host` (your Pi 5's LAN IP, e.g. `192.168.1.50`)
3. Click **Start**.

### Option B: Standalone Docker on Raspberry Pi OS
```bash
cd docker
./install-pi5.sh
```
*(It will prompt for your Gemini key, Pi 5 IP, and HA token, build the ARM64 container, and start Alfred on port `12800`.)*

Verify Alfred is running:
```bash
curl http://<YOUR_PI_5_IP>:12800/alfred/health
```

---

## Step 4 — Connect StackChan to Wi-Fi & Your Pi 5

1. Power on your freshly flashed StackChan. On first boot it creates a Wi-Fi setup hotspot (`Xiaozhi-XXXX`).
2. Connect with your phone/laptop and open `http://192.168.4.1`.
3. Enter your home Wi-Fi credentials and set the **OTA / Server URL** to:
   `http://<YOUR_PI_5_IP>:12800/xiaozhi/ota/`
4. Save & reboot. Alfred will connect automatically and his cyan eyes will wake up!

Test a proactive greeting immediately (bypasses cooldown):
```bash
curl "http://<YOUR_PI_5_IP>:12800/alfred/desk-arrival?force=true"
```

---

## Step 5 — Optional Home Assistant Automations

See `homeassistant/alfred_automations.yaml` for ready-to-paste `rest_command` definitions and automations:
- Greet Alfie when desk PC turns on
- Weekday 08:30 morning briefing
- 15-minute calendar reminders
- Welcome home greeting

---

## Customizing Eye Colour or Rebuilding Firmware

- **Change eye colour** (default cyan):
  ```bash
  python3 firmware/eyes/make_eyes.py firmware/eyes/gifs --colour "#FF8800"
  ```
- **Rebuild firmware automatically:** Push to GitHub and run the included **Build Alfred StackChan Firmware** workflow (`.github/workflows/build-firmware.yml`), or run `firmware/build.sh` locally with ESP-IDF v6.1.


## What's New in v1.3.0

1. **Morning Routine ("Morning Alfred" / "Alfred, I'm awake")** — Immediately calls `morning_briefing`: checks Home Assistant `weather.*` (falling back to free `wttr.in` using `weather_location`, default `London, UK`), fetches today's events from all Home Assistant `calendar.*` entities (`Europe/London`), includes Got to Go uptime status and saved reminders, and delivers a crisp ~20-second Jarvis morning briefing.
2. **Got to Go Live Desk Companion** — Background monitor checks `gottogo_url` (`https://www.got-to-go.co.uk`) every `gottogo_check_interval_minutes` (default `5`). On 2 consecutive failures, Alfred alerts you aloud with `shocked` eyes and notifies Grok Bot + Home Assistant `notify.notify`; announces recovery with `happy` eyes. Includes `check_got_to_go` voice tool and `POST /alfred/gottogo-event` milestone webhook.
3. **True Face Recognition on the Pi 5** — Zero extra ESP32 SRAM! Reference photos live in `/data/faces/` and are matched via Gemini Vision (`gemini-2.5-flash`, $0 free tier). Voice tools: `enroll_face(name)`, `list_enrolled_faces()`, `forget_face(name)`, `identify_person()`. Hooked into desk arrival and Sentry Mode.
4. **Two-Way Grok Bot Voice Relay** — `POST /alfred/speak-from-grok` (authenticated via `Authorization: Bearer <grok_bot_webhook_secret>`) lets Grok Bot speak directly through Alfred's speaker with a chosen emotion.
5. **Focus & Desk Coach** — Voice tools `start_focus_mode(minutes?)` (default 25), `stop_focus_mode()`, `focus_status()`. Suppresses non-urgent greetings/waves, shows `cool` eyes, optionally activates HA `focus_scene`, updates the screen timer, and announces completion. Continuous desk-sitting coach gives one gentle stretch/hydration nudge after `desk_nudge_minutes` (default `120`, `0` to disable, respecting quiet hours).
6. **Music & Room-Mood Sync** — Polls Home Assistant `media_player.*` every 10s (`music_sync_enabled: true`); when music is playing and Alfred is idle, performs a gentle rhythmic head bob that stops immediately when you speak or wave.
7. **Tap-to-Glance Screen Modes** — Short-tapping the CoreS3 touchscreen while idle shows a 6-second **Glance Card** overlay (time, date, local weather, active focus timer), then returns to Alfred's animated cyan eyes (hold ≥500ms or tap while talking to toggle chat).
8. **Touchscreen Grok Bot Picker** — Saying *"Alfred, can I talk to Grok Bot"*, *"Show my Grok Bots"*, or *"Switch Grok Bot"* replaces Alfred's eyes with a full-screen 320×240 picker showing flash-const 64×64 avatar cards for **Alfred**, **Cameron**, and **Finn Dyer**. Tapping any card selects that bot on the server (including `target_bot` and `target_bot_id` in webhook payloads), shows `Connected: <Name>`, and returns to eyes.
