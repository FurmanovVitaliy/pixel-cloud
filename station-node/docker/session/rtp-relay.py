#!/usr/bin/env python3
"""Forwards every UDP datagram that reaches 127.0.0.1:<port> to a unix datagram socket.

The session container has no network: GStreamer sends RTP to the container's own
loopback, and this relay hands each packet to the station through a socket in the directory
mounted from the host.

A keyframe arrives as a burst of a few hundred packets, so the UDP socket gets the largest
receive buffer the system allows, and a packet the station cannot take at once waits
a little before it is dropped. Every ten seconds the relay logs how many packets it dropped.
"""
import socket
import sys
import time

RECEIVE_BUFFER = 4 << 20  # bytes; the kernel caps it at net.core.rmem_max
SEND_WAIT = 0.02  # seconds a packet may wait for room in the station's queue
REPORT_EVERY = 10.0  # seconds


def main() -> None:
    port, path = int(sys.argv[1]), sys.argv[2]
    src = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    src.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, RECEIVE_BUFFER)
    src.bind(("127.0.0.1", port))
    dst = socket.socket(socket.AF_UNIX, socket.SOCK_DGRAM)
    dst.settimeout(SEND_WAIT)

    sent = dropped = 0
    report_at = time.monotonic() + REPORT_EVERY
    print(f"relay {port} -> {path}, receive buffer {src.getsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF)} bytes",
          file=sys.stderr, flush=True)
    while True:
        data = src.recv(65535)
        try:
            dst.sendto(data, path)
            sent += 1
        except (socket.timeout, BlockingIOError, ConnectionRefusedError, FileNotFoundError):
            dropped += 1
        now = time.monotonic()
        if now >= report_at:
            if dropped:
                print(f"sent {sent}, dropped {dropped} for want of room at the station", file=sys.stderr, flush=True)
            sent = dropped = 0
            report_at = now + REPORT_EVERY


if __name__ == "__main__":
    main()
