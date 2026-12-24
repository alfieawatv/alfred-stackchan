#!/usr/bin/env bash
# Build the Alfred StackChan firmware for M5Stack CoreS3 (K151):
#   upstream xiaozhi-esp32 (pinned commit) + xiaozhi-esp32-alfred.patch + animated eyes.
#
# Requires ESP-IDF v6.1 in the current shell:
#   . $IDF_PATH/export.sh
#
# Options (environment variables):
#   LANG_CODE  UI/voice-prompt language   (default en-US)
#   WAKE_WORD  esp-sr wake word model     (default wn9_jarvis_tts -> "Jarvis")
#   WORK       checkout/build directory   (default ./build-work)
set -euo pipefail

UPSTREAM=https://github.com/78/xiaozhi-esp32.git
UPSTREAM_COMMIT=4632dc51f0a5ad26e08542e131e6e48da41e4ff3
LANG_CODE=${LANG_CODE:-en-US}
WAKE_WORD=${WAKE_WORD:-custom}
HERE=$(cd "$(dirname "$0")" && pwd)
WORK=${WORK:-$HERE/build-work}

if [ ! -d "$WORK/.git" ]; then
    git clone "$UPSTREAM" "$WORK"
    git -C "$WORK" checkout -q "$UPSTREAM_COMMIT"
    git -C "$WORK" apply --index "$HERE/xiaozhi-esp32-alfred.patch"
fi
cd "$WORK"

build() {
    if [ "$WAKE_WORD" = "custom" ]; then
        python3 ./scripts/build.py m5stack/core-s3 --language "$LANG_CODE"
    else
        python3 ./scripts/build.py m5stack/core-s3 --language "$LANG_CODE" --wake-word "$WAKE_WORD"
    fi
}

# Replace otto-gif emoji set with our 21 animated eye expressions
GIFS=managed_components/txp666__otto-emoji-gif-component/gifs
[ -d "$GIFS" ] || build
cp "$HERE"/eyes/gifs/*.gif "$GIFS"/
build

mkdir -p "$HERE/bin"
if [ -f "$WORK/build/merged-binary.bin" ]; then
    cp "$WORK/build/merged-binary.bin" "$HERE/bin/alfred-stackchan-cores3-merged.bin"
fi
if [ -f "$WORK/build/xiaozhi.bin" ]; then
    cp "$WORK/build/xiaozhi.bin" "$HERE/bin/alfred-app.bin"
fi
if [ -f "$WORK/build/generated_assets.bin" ]; then
    cp "$WORK/build/generated_assets.bin" "$HERE/bin/alfred-assets.bin"
fi

echo ""
echo "Done! Compiled images in $HERE/bin:"
ls -lh "$HERE/bin/"
