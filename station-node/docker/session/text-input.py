#!/usr/bin/env python3
"""Types the text the station sends into the game's X display, and presses the player's
keys and moves their mouse there.

The browser sends a text, a key or the mouse on the input channel, the station hands it to this
helper as a line on <socket dir>/text.sock, a socket the station listens on, and the helper puts it
into gamescope's Xwayland with XTest. Nothing reaches the station's own input devices. A text is
printable ASCII, up to 64 characters, typed as key presses of a US layout. A key or the mouse is a
line that starts with ESC, which an older helper drops:
  ESC k <evdev code> <1|0>   a key pressed or released
  ESC m <dx> <dy>            the mouse moved
  ESC b <button> <1|0>       a button (1 left, 2 middle, 3 right, 8 back, 9 forward)
  ESC w <steps>              the wheel, up when positive
  ESC r                      release all: the player's stream ended

The helper sends back where the game's cursor is and whether the game shows it, for the page to
draw the player's cursor over the picture: gamescope leaves the cursor out of the stream. The place is in the window gamescope shows (GAMESCOPE_FOCUSED_WINDOW), which it fits into
the picture whole: a sign-in window smaller than the screen fills the picture too. A line on every
change, and once a second:
  c <x> <y> <window width> <window height> <1|0>
"""
import ctypes
import socket
import sys
import threading
import time

MAX_TEXT = 64
KEY_GAP = 0.03  # seconds between key events: games read the keyboard once a frame
XK_SHIFT_L = 0xFFE1
ESC = "\x1b"
# X's keycode of an evdev key: the evdev code + 8, in every layout xkb's evdev rules make.
EVDEV_TO_X = 8
MAX_KEY = 247
BUTTONS = {1, 2, 3, 8, 9}
CURSOR_PERIOD = 1 / 60  # seconds between looks at the cursor: a frame of the stream
CURSOR_REPEAT = 1.0  # the same cursor is sent again after this: the station may have missed it


def open_display(name: bytes):
    x11 = ctypes.CDLL("libX11.so.6")
    xtst = ctypes.CDLL("libXtst.so.6")
    x11.XOpenDisplay.restype = ctypes.c_void_p
    x11.XOpenDisplay.argtypes = [ctypes.c_char_p]
    x11.XKeysymToKeycode.argtypes = [ctypes.c_void_p, ctypes.c_ulong]
    x11.XKeysymToKeycode.restype = ctypes.c_ubyte
    x11.XKeycodeToKeysym.argtypes = [ctypes.c_void_p, ctypes.c_ubyte, ctypes.c_int]
    x11.XKeycodeToKeysym.restype = ctypes.c_ulong
    x11.XFlush.argtypes = [ctypes.c_void_p]
    xtst.XTestFakeKeyEvent.argtypes = [ctypes.c_void_p, ctypes.c_uint, ctypes.c_int, ctypes.c_ulong]
    xtst.XTestFakeButtonEvent.argtypes = [ctypes.c_void_p, ctypes.c_uint, ctypes.c_int, ctypes.c_ulong]
    xtst.XTestFakeRelativeMotionEvent.argtypes = [ctypes.c_void_p, ctypes.c_int, ctypes.c_int, ctypes.c_ulong]
    display = x11.XOpenDisplay(name)
    return (x11, xtst, display) if display else None


class XFixesCursorImage(ctypes.Structure):
    _fields_ = [
        ("x", ctypes.c_short), ("y", ctypes.c_short),
        ("width", ctypes.c_ushort), ("height", ctypes.c_ushort),
        ("xhot", ctypes.c_ushort), ("yhot", ctypes.c_ushort),
        ("cursor_serial", ctypes.c_ulong),
        ("pixels", ctypes.POINTER(ctypes.c_ulong)),
        ("atom", ctypes.c_ulong),
        ("name", ctypes.c_char_p),
    ]


def open_cursor_display(name: bytes):
    """A display of its own for the cursor: Xlib's connection is not shared between threads."""
    x11 = ctypes.CDLL("libX11.so.6")
    xfixes = ctypes.CDLL("libXfixes.so.3")
    x11.XOpenDisplay.restype = ctypes.c_void_p
    x11.XOpenDisplay.argtypes = [ctypes.c_char_p]
    x11.XDefaultScreen.argtypes = [ctypes.c_void_p]
    x11.XDisplayWidth.argtypes = [ctypes.c_void_p, ctypes.c_int]
    x11.XDisplayHeight.argtypes = [ctypes.c_void_p, ctypes.c_int]
    x11.XFree.argtypes = [ctypes.c_void_p]
    x11.XDefaultRootWindow.argtypes = [ctypes.c_void_p]
    x11.XDefaultRootWindow.restype = ctypes.c_ulong
    x11.XInternAtom.argtypes = [ctypes.c_void_p, ctypes.c_char_p, ctypes.c_int]
    x11.XInternAtom.restype = ctypes.c_ulong
    x11.XGetWindowProperty.argtypes = [
        ctypes.c_void_p, ctypes.c_ulong, ctypes.c_ulong, ctypes.c_long, ctypes.c_long, ctypes.c_int, ctypes.c_ulong,
        ctypes.POINTER(ctypes.c_ulong), ctypes.POINTER(ctypes.c_int), ctypes.POINTER(ctypes.c_ulong),
        ctypes.POINTER(ctypes.c_ulong), ctypes.POINTER(ctypes.POINTER(ctypes.c_ulong)),
    ]
    x11.XGetGeometry.argtypes = [ctypes.c_void_p, ctypes.c_ulong] + [ctypes.c_void_p] * 7
    x11.XTranslateCoordinates.argtypes = [
        ctypes.c_void_p, ctypes.c_ulong, ctypes.c_ulong, ctypes.c_int, ctypes.c_int,
        ctypes.POINTER(ctypes.c_int), ctypes.POINTER(ctypes.c_int), ctypes.POINTER(ctypes.c_ulong),
    ]
    # A window gone between two calls is an X error: Xlib's own handler would end the helper.
    x11.XSetErrorHandler(IGNORE_X_ERRORS)
    xfixes.XFixesGetCursorImage.argtypes = [ctypes.c_void_p]
    xfixes.XFixesGetCursorImage.restype = ctypes.POINTER(XFixesCursorImage)
    display = x11.XOpenDisplay(name)
    return (x11, xfixes, display) if display else None


IGNORE_X_ERRORS = ctypes.CFUNCTYPE(ctypes.c_int, ctypes.c_void_p, ctypes.c_void_p)(lambda display, event: 0)


def focused_window(x) -> tuple[int, int, int, int] | None:
    """The place on the screen and the size of the window gamescope shows; None without one."""
    x11, _, display = x
    root = x11.XDefaultRootWindow(display)
    atom = x11.XInternAtom(display, b"GAMESCOPE_FOCUSED_WINDOW", 1)
    if not atom:
        return None
    kind, size, count, after = ctypes.c_ulong(), ctypes.c_int(), ctypes.c_ulong(), ctypes.c_ulong()
    data = ctypes.POINTER(ctypes.c_ulong)()
    if x11.XGetWindowProperty(display, root, atom, 0, 1, 0, 0, ctypes.byref(kind), ctypes.byref(size),
                              ctypes.byref(count), ctypes.byref(after), ctypes.byref(data)) != 0 or not data:
        return None
    window = data[0] if count.value else 0
    x11.XFree(data)
    if not window:
        return None
    parent, gx, gy = ctypes.c_ulong(), ctypes.c_int(), ctypes.c_int()
    width, height, border, depth = ctypes.c_uint(), ctypes.c_uint(), ctypes.c_uint(), ctypes.c_uint()
    if not x11.XGetGeometry(display, window, ctypes.byref(parent), ctypes.byref(gx), ctypes.byref(gy),
                            ctypes.byref(width), ctypes.byref(height), ctypes.byref(border), ctypes.byref(depth)):
        return None
    left, top, child = ctypes.c_int(), ctypes.c_int(), ctypes.c_ulong()
    if not x11.XTranslateCoordinates(display, window, root, 0, 0, ctypes.byref(left), ctypes.byref(top), ctypes.byref(child)):
        return None
    return left.value, top.value, width.value, height.value


def in_window(px: int, py: int, window: tuple[int, int, int, int]) -> tuple[int, int]:
    """The pointer's place in the window, kept inside it: gamescope shows nothing of the screen beyond."""
    left, top, width, height = window
    return min(max(px - left, 0), width - 1), min(max(py - top, 0), height - 1)


def cursor_shown(pixels, count: int) -> bool:
    """A cursor of no opaque pixel is the game's hidden one (gamescope tells it so too)."""
    return any(pixels[i] >> 24 for i in range(count))


def cursor_line(x: int, y: int, width: int, height: int, shown: bool) -> str:
    return f"c {x} {y} {width} {height} {1 if shown else 0}\n"


def watch_cursor(sock: socket.socket, display_name: bytes, stop: threading.Event) -> None:
    """Sends the station the cursor's place and whether it shows until stop or the socket goes."""
    x = None
    serial, shown, last, sent_at = None, False, None, 0.0
    while not stop.is_set():
        if x is None:
            x = open_cursor_display(display_name)
            if x is None:
                stop.wait(1)  # the game's display is not up yet
                continue
        x11, xfixes, display = x
        image = xfixes.XFixesGetCursorImage(display)
        if image:
            img = image.contents
            if img.cursor_serial != serial:
                serial = img.cursor_serial
                shown = cursor_shown(img.pixels, img.width * img.height)
            px, py = img.x, img.y
            x11.XFree(image)
            window = focused_window(x)
            if window is None or window[2] <= 0 or window[3] <= 0:
                screen = x11.XDefaultScreen(display)
                window = (0, 0, x11.XDisplayWidth(display, screen), x11.XDisplayHeight(display, screen))
            line = cursor_line(*in_window(px, py, window), window[2], window[3], shown)
            now = time.monotonic()
            if line != last or now - sent_at >= CURSOR_REPEAT:
                try:
                    sock.sendall(line.encode())
                except OSError:
                    return
                last, sent_at = line, now
        stop.wait(CURSOR_PERIOD)


def type_text(x, text: str) -> None:
    x11, xtst, display = x

    def key(code: int, down: bool) -> None:
        xtst.XTestFakeKeyEvent(display, code, 1 if down else 0, 0)
        x11.XFlush(display)
        time.sleep(KEY_GAP)

    shift = x11.XKeysymToKeycode(display, XK_SHIFT_L)
    for ch in text:
        keysym = ord(ch)  # Latin-1 keysyms equal the character's code
        code = x11.XKeysymToKeycode(display, keysym)
        if not code:
            continue
        shifted = x11.XKeycodeToKeysym(display, code, 0) != keysym
        if shifted:
            key(shift, True)
        key(code, True)
        key(code, False)
        if shifted:
            key(shift, False)


class Pointer:
    """The keys and buttons the player holds, so that they are released when the stream ends."""

    def __init__(self, x):
        self.x = x
        self.keys: set[int] = set()
        self.buttons: set[int] = set()

    def key(self, code: int, down: bool) -> None:
        x11, xtst, display = self.x
        xtst.XTestFakeKeyEvent(display, code + EVDEV_TO_X, 1 if down else 0, 0)
        (self.keys.add if down else self.keys.discard)(code)
        x11.XFlush(display)

    def button(self, button: int, down: bool) -> None:
        x11, xtst, display = self.x
        xtst.XTestFakeButtonEvent(display, button, 1 if down else 0, 0)
        (self.buttons.add if down else self.buttons.discard)(button)
        x11.XFlush(display)

    def move(self, dx: int, dy: int) -> None:
        x11, xtst, display = self.x
        xtst.XTestFakeRelativeMotionEvent(display, dx, dy, 0)
        x11.XFlush(display)

    def wheel(self, steps: int) -> None:
        x11, xtst, display = self.x
        button = 4 if steps > 0 else 5
        for _ in range(min(abs(steps), 20)):
            xtst.XTestFakeButtonEvent(display, button, 1, 0)
            xtst.XTestFakeButtonEvent(display, button, 0, 0)
        x11.XFlush(display)

    def release(self) -> None:
        for code in list(self.keys):
            self.key(code, False)
        for button in list(self.buttons):
            self.button(button, False)


def command(pointer: Pointer, line: str) -> None:
    """Does one ESC line; a line out of bounds is dropped."""
    parts = line[1:].split()
    if not parts:
        return
    try:
        args = [int(a) for a in parts[1:]]
    except ValueError:
        return
    match parts[0], args:
        case "k", [code, down] if 1 <= code <= MAX_KEY:
            pointer.key(code, down == 1)
        case "m", [dx, dy] if abs(dx) <= 4000 and abs(dy) <= 4000:
            pointer.move(dx, dy)
        case "b", [button, down] if button in BUTTONS:
            pointer.button(button, down == 1)
        case "w", [steps] if steps:
            pointer.wheel(steps)
        case "r", []:
            pointer.release()


def printable(text: str) -> bool:
    return 0 < len(text) <= MAX_TEXT and all(0x20 <= ord(c) <= 0x7E for c in text)


def main() -> None:
    path, display_name = sys.argv[1], sys.argv[2].encode()
    print(f"text input from {path} for display {display_name.decode()}", file=sys.stderr, flush=True)
    x = None
    pointer = None
    while True:
        try:
            sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            sock.connect(path)
        except OSError:
            time.sleep(1)  # the station's socket is not there yet, or it went away
            continue
        stop = threading.Event()
        threading.Thread(target=watch_cursor, args=(sock, display_name, stop), daemon=True).start()
        for raw in sock.makefile("rb"):
            try:
                line = raw.rstrip(b"\n").decode("ascii")
            except UnicodeDecodeError:
                continue
            if not line.startswith(ESC) and not printable(line):
                continue
            if x is None:
                x = open_display(display_name)
                if x is None:
                    print("the game's display is not up yet, the input is dropped", file=sys.stderr, flush=True)
                    continue
                pointer = Pointer(x)
            if line.startswith(ESC):
                command(pointer, line)
            else:
                type_text(x, line)
        # The station went: nothing the player held stays pressed.
        stop.set()
        if pointer is not None:
            pointer.release()
        sock.close()


if __name__ == "__main__":
    main()
