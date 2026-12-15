#!/bin/sh
# Rebuild the embedded proxy. The ELF is committed: a station build does not need a compiler,
# and self-update replaces only the station binary, which carries this file inside.
set -eu
cd "$(dirname "$0")"
# The ELF lives in the Go package. A .c file next to the .go files makes `go build` demand cgo.
# shellcheck disable=SC2046
gcc -O2 -Wall -Wextra -Werror -pthread -o ../uinput-proxy uinput-proxy.c $(pkg-config --cflags --libs fuse3)
strip ../uinput-proxy
