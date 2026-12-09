"""The text helper's keys and mouse: what each ESC line presses in XTest."""
import importlib.util
import unittest
from pathlib import Path

spec = importlib.util.spec_from_file_location("text_input", Path(__file__).resolve().parent.parent / "text-input.py")
ti = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ti)


class FakeX:
    """libX11 and libXtst as the helper calls them, keeping what was pressed."""

    def __init__(self):
        self.events = []

    def XFlush(self, display):
        pass

    def XTestFakeKeyEvent(self, display, code, down, delay):
        self.events.append(("key", code, down))

    def XTestFakeButtonEvent(self, display, button, down, delay):
        self.events.append(("button", button, down))

    def XTestFakeRelativeMotionEvent(self, display, dx, dy, delay):
        self.events.append(("move", dx, dy))


class CommandTest(unittest.TestCase):
    def setUp(self):
        self.x = FakeX()
        self.pointer = ti.Pointer((self.x, self.x, object()))

    def test_keys_go_by_their_x_keycode(self):
        ti.command(self.pointer, "\x1bk 30 1")
        ti.command(self.pointer, "\x1bk 30 0")
        self.assertEqual(self.x.events, [("key", 38, 1), ("key", 38, 0)])

    def test_mouse_buttons_and_wheel(self):
        ti.command(self.pointer, "\x1bm -5 7")
        ti.command(self.pointer, "\x1bb 3 1")
        ti.command(self.pointer, "\x1bw -2")
        self.assertEqual(
            self.x.events,
            [("move", -5, 7), ("button", 3, 1), ("button", 5, 1), ("button", 5, 0), ("button", 5, 1), ("button", 5, 0)],
        )

    def test_reset_releases_what_is_held(self):
        ti.command(self.pointer, "\x1bk 42 1")
        ti.command(self.pointer, "\x1bb 1 1")
        self.x.events.clear()
        ti.command(self.pointer, "\x1br")
        self.assertCountEqual(self.x.events, [("key", 50, 0), ("button", 1, 0)])
        ti.command(self.pointer, "\x1br")
        self.assertEqual(len(self.x.events), 2, "nothing is released twice")

    def test_out_of_bounds_is_dropped(self):
        for line in ["\x1bk 0 1", "\x1bk 300 1", "\x1bb 4 1", "\x1bm 99999 0", "\x1bw 0", "\x1bk x 1", "\x1b", "\x1bz 1"]:
            ti.command(self.pointer, line)
        self.assertEqual(self.x.events, [])



class CursorTest(unittest.TestCase):
    """The game's cursor for the page."""

    def test_a_cursor_of_no_opaque_pixel_is_hidden(self):
        self.assertFalse(ti.cursor_shown([0x00FFFFFF] * 4, 4))
        self.assertFalse(ti.cursor_shown([], 0))
        self.assertTrue(ti.cursor_shown([0, 0, 0xFF000000, 0], 4))

    def test_only_the_cursor_s_own_pixels_are_read(self):
        self.assertFalse(ti.cursor_shown([0, 0xFF000000], 1))

    def test_the_place_is_in_the_window_gamescope_shows(self):
        self.assertEqual(ti.in_window(700, 500, (200, 100, 1280, 720)), (500, 400))
        self.assertEqual(ti.in_window(1900, 50, (200, 100, 1280, 720)), (1279, 0))

    def test_line(self):
        self.assertEqual(ti.cursor_line(1360, 740, 2560, 1440, True), "c 1360 740 2560 1440 1\n")
        self.assertEqual(ti.cursor_line(0, 0, 1920, 1080, False), "c 0 0 1920 1080 0\n")


if __name__ == "__main__":
    unittest.main()
