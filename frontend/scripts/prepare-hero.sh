#!/usr/bin/env bash
# Cuts the background videos of the home page out of longer clips and writes them, with a
# poster frame each, to public/hero/ (git-ignored: tens of MB).
#
#   scripts/prepare-hero.sh [source-dir]      default: ./videos
#
# Each line of CLIPS is "<name> <source file> <start second> <crop> <poster second>": the fragment
# starts there, crop (ffmpeg w:h:x:y, from cropdetect) cuts the letterbox bars baked into the source,
# and the poster is the frame that many seconds in, past a fade from black or a title card. Each
# fragment is written twice: in 1080p, and in 720p for a phone (<name>-720.webm).
set -euo pipefail

src=${1:-"./videos"}
out="$(cd "$(dirname "$0")/.." && pwd)/public/hero"
length=30 # seconds per fragment

CLIPS=(
  "elden-ring-reveal e8wHJsFEKAM.mp4 30 1920:816:0:132 2.6"
  "last-of-us vzHYejoIldQ.mp4 52 3840:2160:0:0 1.2"
  "witcher 33TzIUdA_b8.webm 14 3840:1600:0:0 15"
  "elden-ring K_03kFqWfqs.mp4 40 3840:1790:0:262 3.8"
)

# encode <width> <crf> <output>: VP9 at constant quality, no sound, a muted
# background loop.
encode() {
  ffmpeg -hide_banner -loglevel error -y -ss "$start" -t "$length" -i "$src/$file" \
    -an -vf "crop=$crop,scale=$1:-2,fps=30" -c:v libvpx-vp9 -b:v 0 -crf "$2" -row-mt 1 \
    -deadline good -cpu-used 2 "$3"
}

mkdir -p "$out"
for clip in "${CLIPS[@]}"; do
  read -r name file start crop poster <<<"$clip"
  echo "→ $name"
  encode 1920 31 "$out/$name.webm"
  encode 1280 35 "$out/$name-720.webm"
  ffmpeg -hide_banner -loglevel error -y -ss "$(awk "BEGIN { print $start + $poster }")" -i "$src/$file" \
    -frames:v 1 -vf "crop=$crop,scale=1920:-2" -q:v 4 "$out/$name.jpg"
done
du -h "$out"/*
