#!/usr/bin/env python3
"""Hands the player's microphone from the station to GStreamer.

The station takes the browser's microphone as RTP, Opus, and writes each packet, its length first
(2 bytes, big endian: RFC 4571), to <socket dir>/mic.sock, a socket the station listens on. This
helper connects to it and copies whole packets to its stdout, where GStreamer's rtpstreamdepay
reads them. When the station goes it connects again; a packet is never cut in two.
"""
import socket
import sys
import time

MAX_PACKET = 1500


def read_exact(conn: socket.socket, n: int) -> bytes | None:
    data = b""
    while len(data) < n:
        chunk = conn.recv(n - len(data))
        if not chunk:
            return None
        data += chunk
    return data


def main() -> None:
    path = sys.argv[1]
    out = sys.stdout.buffer
    print(f"microphone from {path}", file=sys.stderr, flush=True)
    while True:
        try:
            conn = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            conn.connect(path)
        except OSError:
            time.sleep(1)  # the station's socket is not there yet, or it went away
            continue
        while True:
            head = read_exact(conn, 2)
            if head is None:
                break
            size = int.from_bytes(head, "big")
            body = read_exact(conn, size)
            if body is None:
                break
            if 0 < size <= MAX_PACKET:
                out.write(head + body)
                out.flush()
        conn.close()


if __name__ == "__main__":
    main()
