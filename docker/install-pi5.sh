#!/usr/bin/env bash
# One-command installer for Alfred StackChan Voice Server on Raspberry Pi 5 (Docker)
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SCRIPT_DIR"

echo "=== Alfred StackChan Pi 5 Installer ==="

if ! command -v docker >/dev/null 2>&1; then
  echo "Docker not found. Installing Docker..."
  curl -fsSL https://get.docker.com | sh
  sudo usermod -aG docker "$USER" || true
  echo "Docker installed. If permission errors occur, log out and back in, then re-run this script."
fi

if [ ! -f .env ]; then
  cp .env.example .env
  DETECTED_IP="$(hostname -I 2>/dev/null | awk '{print $1}' || true)"
  echo ""
  read -r -p "Enter your free Google Gemini API key (from aistudio.google.com/apikey): " GEMINI_KEY
  read -r -p "Enter your Raspberry Pi 5 LAN IP [${DETECTED_IP:-192.168.1.50}]: " PI_IP
  PI_IP="${PI_IP:-${DETECTED_IP:-192.168.1.50}}"
  read -r -p "Enter your Home Assistant Long-Lived Access Token: " HA_TOKEN

  sed -i "s|^GEMINI_API_KEY=.*|GEMINI_API_KEY=${GEMINI_KEY}|" .env
  sed -i "s|^LOCAL_HOST=.*|LOCAL_HOST=${PI_IP}|" .env
  sed -i "s|^HA_WS_URL=.*|HA_WS_URL=ws://${PI_IP}:8123/api/websocket|" .env
  sed -i "s|^HA_MCP_TOKEN=.*|HA_MCP_TOKEN=${HA_TOKEN}|" .env
  echo "Saved configuration to $SCRIPT_DIR/.env"
fi

mkdir -p "$SCRIPT_DIR/data"
echo "Building and starting Alfred StackChan server (first ARM64 build takes ~2-3 minutes)..."
docker compose up -d --build

echo ""
echo "Alfred is up! Check health:"
echo "  curl http://localhost:12800/alfred/health"
echo "Point your StackChan OTA URL to:"
echo "  http://$(grep '^LOCAL_HOST=' .env | cut -d= -f2):12800/xiaozhi/ota/"
