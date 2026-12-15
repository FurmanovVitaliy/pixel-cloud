#!/usr/bin/env python3
"""Prints the SDL GUID and index of the session's gamepad, for a game that takes its joystick by GUID.

The station gives the session one virtual gamepad, named after the player and with the ids of the
player's own pad: its GUID changes with every pad, so a game's config cannot carry it. Prints
"<index> <guid>" of the station's pad (or of the first joystick when none has its name), or nothing
when SDL sees no joystick.
"""
import ctypes
import sys

SDL_INIT_JOYSTICK = 0x200
STATION_PAD = b"virtual-gamepad"


class GUID(ctypes.Structure):
    _fields_ = [("data", ctypes.c_uint8 * 16)]


def main() -> int:
    try:
        sdl = ctypes.CDLL("libSDL3.so.0")
    except OSError:
        return 0
    sdl.SDL_Init.argtypes = [ctypes.c_uint32]
    sdl.SDL_Init.restype = ctypes.c_bool
    sdl.SDL_GetJoysticks.restype = ctypes.POINTER(ctypes.c_uint32)
    sdl.SDL_GetJoystickNameForID.restype = ctypes.c_char_p
    sdl.SDL_GetJoystickGUIDForID.restype = GUID
    sdl.SDL_GUIDToString.argtypes = [GUID, ctypes.c_char_p, ctypes.c_int]
    if not sdl.SDL_Init(SDL_INIT_JOYSTICK):
        return 0
    count = ctypes.c_int(0)
    ids = sdl.SDL_GetJoysticks(ctypes.byref(count))
    if not ids or count.value == 0:
        return 0
    chosen = 0
    for i in range(count.value):
        if (sdl.SDL_GetJoystickNameForID(ids[i]) or b"").startswith(STATION_PAD):
            chosen = i
            break
    buf = ctypes.create_string_buffer(33)
    sdl.SDL_GUIDToString(sdl.SDL_GetJoystickGUIDForID(ids[chosen]), buf, len(buf))
    print(chosen, buf.value.decode())
    return 0


if __name__ == "__main__":
    sys.exit(main())
