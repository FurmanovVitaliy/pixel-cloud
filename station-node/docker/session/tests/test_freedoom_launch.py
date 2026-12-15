"""freedoom-launch.sh: Chocolate Doom's config takes the session's gamepad by its GUID."""
import os
import subprocess
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent.parent / "freedoom-launch.sh"


def launch(pad_line):
    """Runs the script with joystick-guid.py answering pad_line; returns the config it wrote."""
    with tempfile.TemporaryDirectory() as tmp:
        bin_dir = Path(tmp, "bin")
        bin_dir.mkdir()
        python = bin_dir / "python3"
        python.write_text(f"#!/bin/sh\nprintf '%s' '{pad_line}'\n")
        python.chmod(0o755)
        iwad = Path(tmp, "freedoom2.wad")
        iwad.write_bytes(b"IWAD")
        env = dict(
            os.environ,
            HOME=tmp,
            PATH=f"{bin_dir}:{os.environ['PATH']}",
            FREEDOOM_IWAD=str(iwad),
            CHOCOLATE_DOOM="/bin/true",
        )
        subprocess.run(["bash", str(SCRIPT)], env=env, check=True, capture_output=True)
        return Path(tmp, ".local/share/chocolate-doom/chocolate-doom.cfg").read_text()


def value(config, key):
    for line in config.splitlines():
        parts = line.split(None, 1)
        if parts and parts[0] == key:
            return parts[1].strip() if len(parts) > 1 else ""
    raise AssertionError(f"{key} is not in the config")


class Gamepad(unittest.TestCase):
    # Chocolate Doom opens no joystick without joystick_guid; the station's pad carries the ids
    # of the player's own pad, so the GUID is the one found at the start.
    def test_the_config_names_the_found_pad(self):
        config = launch("1 0300c12cc82d00000631000014010000\n")
        self.assertEqual(value(config, "joystick_guid"), '"0300c12cc82d00000631000014010000"')
        self.assertEqual(value(config, "joystick_index"), "1")

    def test_without_a_pad_the_game_still_starts(self):
        config = launch("")
        self.assertEqual(value(config, "joystick_guid"), '""')
        self.assertEqual(value(config, "joystick_index"), "0")


if __name__ == "__main__":
    unittest.main()
