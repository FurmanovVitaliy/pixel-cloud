#!/usr/bin/env bash
# Cuts the background videos of the home page out of longer clips and writes them, with a
# poster frame each, to public/hero/ (git-ignored: tens of MB).
#
#   scripts/prepare-hero.sh [source-dir]      default: ./videos
#
# Each line of CLIPS is "<source file> <start second> <crop>": the fragment starts there, and
# crop (ffmpeg w:h:x:y, from cropdetect) cuts the letterbox bars baked into the source. The
# trailer cut changes its bars from one trailer to the next, so it is zoomed 1.25× instead: the
# middle 1536×864 of the 1920×1080 frame.
set -euo pipefail

src=${1:-"./videos"}
out="$(cd "$(dirname "$0")/.." && pwd)/public/hero"
length=30 # seconds per fragment

CLIPS=(
  "trailers.webm 7 1536:864:192:108"
  "elden-ring.webm 20 1920:816:0:132"
  "last-of-us.webm 30 1920:1080:0:0"
  "witcher.webm 20 1920:800:0:140"
)

mkdir -p "$out"
for clip in "${CLIPS[@]}"; do
  read -r file start crop <<<"$clip"
  name=${file%.*}
  echo "→ $name"
  # VP9 at constant quality, no sound: a muted background loop.
  ffmpeg -hide_banner -loglevel error -y -ss "$start" -t "$length" -i "$src/$file" \
    -an -vf "crop=$crop,scale=1920:-2,fps=30" -c:v libvpx-vp9 -b:v 0 -crf 40 -row-mt 1 \
    -deadline good -cpu-used 4 "$out/$name.webm"
  ffmpeg -hide_banner -loglevel error -y -ss "$start" -i "$src/$file" -frames:v 1 \
    -vf "crop=$crop,scale=1920:-2" -q:v 4 "$out/$name.jpg"
done
du -h "$out"/*
