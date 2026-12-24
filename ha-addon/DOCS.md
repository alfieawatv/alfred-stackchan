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
