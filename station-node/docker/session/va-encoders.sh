#!/usr/bin/env bash
# Prints the codecs the GPU encodes through VA-API, comma-separated: h264, h265, av1, the ones
# there are. GStreamer's va plugin registers an encoder only where the driver has the entry point
# for it, so a GPU without AV1 encoding (AMD's before RDNA 3) has no vaav1enc.
# session.sh builds the encoders it names, and the station runs it in the session image before any
# session: the browser is offered no codec the GPU cannot encode.
set -euo pipefail

codecs=()
for codec in h264 h265 av1; do
    if gst-inspect-1.0 --exists "va${codec}enc"; then
        codecs+=("$codec")
    fi
done
(
    IFS=,
    echo "${codecs[*]}"
)
