#!/usr/bin/env bash
set -euo pipefail

# Support Home Assistant OS Add-on (/data/options.json) AND standalone Docker (.env)
if [ -f /data/options.json ]; then
  opt() { jq -r --arg k "$1" --arg d "$2" 'if .[$k] == null or .[$k] == "" then $d else (.[$k] | tostring) end' /data/options.json; }
  GEMINI_API_KEY="$(opt gemini_api_key "${GEMINI_API_KEY:-}")"
  HA_MCP_TOKEN="$(opt ha_mcp_token "${HA_MCP_TOKEN:-${SUPERVISOR_TOKEN:-}}")"
  HA_WS_URL="$(opt ha_ws_url "${HA_WS_URL:-ws://supervisor/core/websocket}")"
  LOCAL_HOST="$(opt local_host "${LOCAL_HOST:-}")"
  PUBLIC_WS_URL="$(opt public_ws_url "${PUBLIC_WS_URL:-}")"
  GEMINI_MODEL="$(opt gemini_model "${GEMINI_MODEL:-gemini-2.5-flash-native-audio-latest}")"
  GEMINI_VOICE="$(opt gemini_voice "${GEMINI_VOICE:-Charon}")"
  ALFRED_PUSH_VOICE="$(opt alfred_push_voice "${ALFRED_PUSH_VOICE:-Charon}")"
  ALFRED_TIMEZONE="$(opt timezone "${ALFRED_TIMEZONE:-Europe/London}")"
  ALFRED_DESK_COOLDOWN_MINUTES="$(opt desk_cooldown_minutes "${ALFRED_DESK_COOLDOWN_MINUTES:-15}")"
  ALFRED_WAVE_COOLDOWN_SECONDS="$(opt wave_cooldown_seconds "${ALFRED_WAVE_COOLDOWN_SECONDS:-15}")"
  ALFRED_SENTRY_COOLDOWN_SECONDS="$(opt sentry_cooldown_seconds "${ALFRED_SENTRY_COOLDOWN_SECONDS:-60}")"
  SMART_AI_API_KEY="$(opt smart_ai_api_key "${SMART_AI_API_KEY:-}")"
  SMART_AI_BASE_URL="$(opt smart_ai_base_url "${SMART_AI_BASE_URL:-https://api.groq.com/openai/v1}")"
  SMART_AI_MODEL="$(opt smart_ai_model "${SMART_AI_MODEL:-openai/gpt-oss-120b}")"
  GROK_BOT_WEBHOOK_URL="$(opt grok_bot_webhook_url "${GROK_BOT_WEBHOOK_URL:-https://api2.cursor.sh/automations/webhook/0769c686-b5d3-5201-aa61-d9ce7bcde014}")"
  GROK_BOT_WEBHOOK_SECRET="$(opt grok_bot_webhook_secret "${GROK_BOT_WEBHOOK_SECRET:-}")"
  ALFRED_QUIET_START="$(opt quiet_hours_start "${ALFRED_QUIET_START:-23:00}")"
  ALFRED_QUIET_END="$(opt quiet_hours_end "${ALFRED_QUIET_END:-07:00}")"
  TAVILY_API_KEY="$(opt tavily_api_key "${TAVILY_API_KEY:-}")"
  CUSTOM_PROMPT="$(opt system_prompt "")"
  if [ -n "$CUSTOM_PROMPT" ]; then
    SYSTEM_PROMPT="$CUSTOM_PROMPT"
  fi
fi

AI_PROVIDER="${AI_PROVIDER:-gemini}"
GEMINI_API_KEY="${GEMINI_API_KEY:-}"
GEMINI_MODEL="${GEMINI_MODEL:-gemini-2.5-flash-native-audio-latest}"
GEMINI_VOICE="${GEMINI_VOICE:-Charon}"
GEMINI_ENABLE_TOOLS="${GEMINI_ENABLE_TOOLS:-true}"
ALFRED_PUSH_VOICE="${ALFRED_PUSH_VOICE:-${GEMINI_VOICE}}"
ALFRED_PUSH_STYLE="${ALFRED_PUSH_STYLE:-Read aloud in a warm, sharp, composed British butler tone — natural and concise: }"
ALFRED_TIMEZONE="${ALFRED_TIMEZONE:-Europe/London}"
ALFRED_DESK_COOLDOWN_MINUTES="${ALFRED_DESK_COOLDOWN_MINUTES:-15}"
ALFRED_WAVE_COOLDOWN_SECONDS="${ALFRED_WAVE_COOLDOWN_SECONDS:-15}"
ALFRED_SENTRY_COOLDOWN_SECONDS="${ALFRED_SENTRY_COOLDOWN_SECONDS:-60}"
SMART_AI_API_KEY="${SMART_AI_API_KEY:-}"
SMART_AI_BASE_URL="${SMART_AI_BASE_URL:-https://api.groq.com/openai/v1}"
SMART_AI_MODEL="${SMART_AI_MODEL:-openai/gpt-oss-120b}"
GROK_BOT_WEBHOOK_URL="${GROK_BOT_WEBHOOK_URL:-https://api2.cursor.sh/automations/webhook/0769c686-b5d3-5201-aa61-d9ce7bcde014}"
GROK_BOT_WEBHOOK_SECRET="${GROK_BOT_WEBHOOK_SECRET:-}"
ALFRED_QUIET_START="${ALFRED_QUIET_START:-23:00}"
ALFRED_QUIET_END="${ALFRED_QUIET_END:-07:00}"
ALFRED_MEMORY_PATH="${ALFRED_MEMORY_PATH:-/data/alfred_memory.json}"
export ALFRED_MEMORY_PATH

HA_WS_URL="${HA_WS_URL:-ws://homeassistant.local:8123/api/websocket}"
HA_MCP_TOKEN="${HA_MCP_TOKEN:-}"
LOCAL_HOST="${LOCAL_HOST:-127.0.0.1}"
PUBLIC_WS_URL="${PUBLIC_WS_URL:-}"
TAVILY_API_KEY="${TAVILY_API_KEY:-}"
CONVERSATION_IDLE_SECONDS="${CONVERSATION_IDLE_SECONDS:-0}"
SILENCE_DURATION_MS="${SILENCE_DURATION_MS:-1400}"

DEFAULT_PROMPT="You are Alfred, a sharp, warm, Jarvis-meets-British-butler desktop robot sitting on Alfie Watts's desk. Always address him naturally as Sir (classic Jarvis / Alfred style, while knowing his name is Alfie). Keep replies concise — usually 1 to 3 crisp, natural spoken sentences, never robotic, never reading out raw JSON or entity IDs. You have live camera vision from your built-in StackChan camera (use look_now to inspect objects held up, read labels, or check gestures). Whenever you are unsure of an answer, need deep reasoning/coding/complex facts, or Sir asks you to check with ChatGPT or Groq, call ask_smart_ai. When Sir says 'can I talk to Grok Bot' or 'ask Grok Bot to...', call talk_to_grok_bot and confirm 'I've paged Grok Bot for you, Sir—your chat is ready.' When Sir says 'Sentry mode' or 'Turn on sentry mode', call set_sentry_mode(enabled=true); when he says 'Stand down' or 'Turn off sentry mode', call set_sentry_mode(enabled=false). Make smart educated guesses using your live vision, Home Assistant context, and saved memories (remember_fact)."
SYSTEM_PROMPT="${SYSTEM_PROMPT:-$DEFAULT_PROMPT}"
SYSTEM_PROMPT_B64="$(printf '%s' "$SYSTEM_PROMPT" | base64 | tr -d '\n')"

mkdir -p /app/manifest/config /data
cat > /app/manifest/config/config.yaml <<CFG
server:
  address: ":12800"

logger:
  stdout: true
  level: "info"

database:
  default:
    link: ""

jwt:
  secret: ""

admin:
  users: []

rsa:
  server:
    public:
    private:
  client:
    public:
    private:

xiaozhi:
  secret_key:
  generate_license_token:

ai:
  local_host: "${LOCAL_HOST}"
  local_port: 12800
  public_ws_url: "${PUBLIC_WS_URL}"
  ota_https_enabled: false
  ha_ws_url: "${HA_WS_URL}"
  ha_mcp_token: "${HA_MCP_TOKEN}"
  provider: "${AI_PROVIDER}"
  gemini_api_key: "${GEMINI_API_KEY}"
  gemini_model: "${GEMINI_MODEL}"
  gemini_voice: "${GEMINI_VOICE}"
  gemini_enable_tools: ${GEMINI_ENABLE_TOOLS}
  gemini_enable_search: false
  push_voice: "${ALFRED_PUSH_VOICE}"
  push_style: "${ALFRED_PUSH_STYLE}"
  alfred_timezone: "${ALFRED_TIMEZONE}"
  desk_cooldown_minutes: ${ALFRED_DESK_COOLDOWN_MINUTES}
  wave_cooldown_seconds: ${ALFRED_WAVE_COOLDOWN_SECONDS}
  sentry_cooldown_seconds: ${ALFRED_SENTRY_COOLDOWN_SECONDS}
  smart_ai_api_key: "${SMART_AI_API_KEY}"
  smart_ai_base_url: "${SMART_AI_BASE_URL}"
  smart_ai_model: "${SMART_AI_MODEL}"
  grok_bot_webhook_url: "${GROK_BOT_WEBHOOK_URL}"
  grok_bot_webhook_secret: "${GROK_BOT_WEBHOOK_SECRET}"
  quiet_hours_start: "${ALFRED_QUIET_START}"
  quiet_hours_end: "${ALFRED_QUIET_END}"
  tavily_api_key: "${TAVILY_API_KEY}"
  conversation_idle_seconds: ${CONVERSATION_IDLE_SECONDS}
  silence_duration_ms: ${SILENCE_DURATION_MS}
  system_prompt_b64: "${SYSTEM_PROMPT_B64}"
CFG

echo "INFO: Alfred StackChan server starting on :12800"
echo "INFO: ws_endpoint=${PUBLIC_WS_URL:-ws://${LOCAL_HOST}:12800/xiaozhi/ws}"
echo "INFO: ha_ws_url=${HA_WS_URL}  provider=${AI_PROVIDER}  voice=${GEMINI_VOICE}"
echo "INFO: desk_cooldown=${ALFRED_DESK_COOLDOWN_MINUTES}m  quiet_hours=${ALFRED_QUIET_START}-${ALFRED_QUIET_END} (${ALFRED_TIMEZONE})"

exec /app/stackchan-server
