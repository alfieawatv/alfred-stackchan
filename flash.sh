#!/usr/bin/env bash
# Alfred StackChan (M5Stack CoreS3) Backup & Flash Helper (macOS / Linux)
# Usage:
#   ./flash.sh                 # Auto-detect port, back up factory firmware, then flash Alfred
#   ./flash.sh /dev/ttyACM0    # Specify serial port
#   ./flash.sh --skip-backup   # Flash without backing up again
#   ./flash.sh --restore       # Restore previously backed-up factory firmware
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
BIN="$SCRIPT_DIR/firmware/bin/alfred-stackchan-cores3-merged.bin"
BACKUP="$SCRIPT_DIR/factory-backup-16mb.bin"

SKIP_BACKUP=0
RESTORE=0
PORT=""

for arg in "$@"; do
  case "$arg" in
    --skip-backup) SKIP_BACKUP=1 ;;
    --restore) RESTORE=1 ;;
    *) PORT="$arg" ;;
  esac
done

if command -v esptool.py >/dev/null 2>&1; then
  ESPTOOL="esptool.py"
elif command -v esptool >/dev/null 2>&1; then
  ESPTOOL="esptool"
elif python3 -m esptool version >/dev/null 2>&1; then
  ESPTOOL="python3 -m esptool"
else
  echo "esptool not found. Installing via pip..."
  python3 -m pip install --user esptool
  ESPTOOL="python3 -m esptool"
fi

PORT_ARGS=()
if [ -n "$PORT" ]; then
  PORT_ARGS=(--port "$PORT")
fi

if [ "$RESTORE" -eq 1 ]; then
  if [ ! -f "$BACKUP" ]; then
    echo "ERROR: Backup file not found at $BACKUP"
    exit 1
  fi
  echo "Restoring factory firmware from $BACKUP..."
  $ESPTOOL --chip esp32s3 ${PORT_ARGS[@]+"${PORT_ARGS[@]}"} --baud 460800 write-flash 0x0 "$BACKUP"
  echo "Factory firmware restored!"
  exit 0
fi

if [ ! -f "$BIN" ]; then
  echo "ERROR: Compiled firmware not found at $BIN"
  echo "Build it first with firmware/build.sh or download from GitHub Actions."
  exit 1
fi

if [ "$SKIP_BACKUP" -eq 0 ] && [ ! -f "$BACKUP" ]; then
  echo "=== Step 0: Backing up factory 16MB flash to $BACKUP (takes ~3 min) ==="
  $ESPTOOL --chip esp32s3 ${PORT_ARGS[@]+"${PORT_ARGS[@]}"} --baud 460800 read-flash 0x0 0x1000000 "$BACKUP"
  echo "Backup saved to $BACKUP"
else
  echo "Skipping backup (already exists or --skip-backup passed)."
fi

echo "=== Step 1: Flashing Alfred StackChan firmware (12MB merged image at 0x0) ==="
$ESPTOOL --chip esp32s3 ${PORT_ARGS[@]+"${PORT_ARGS[@]}"} --baud 460800 write-flash --flash-mode dio --flash-freq 80m --flash-size 16MB 0x0 "$BIN"

echo ""
echo "Done! Unplug/replug or press Reset on your StackChan."
echo "Next: connect to the StackChan Wi-Fi hotspot to set your Wi-Fi and Pi 5 OTA URL:"
echo "  http://<YOUR_PI_5_IP>:12800/xiaozhi/ota/"
