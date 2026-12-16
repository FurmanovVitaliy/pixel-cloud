"""steam-launch.sh: the launch waits out Steam's cloud sync, and a launch turned down ends the session."""
import os
import re
import subprocess
import tempfile
import unittest
from pathlib import Path

SCRIPT = (Path(__file__).resolve().parent.parent / "steam-launch.sh").read_text()

APP = "892970"


def function(name):
    m = re.search(r"^" + name + r"\(\) \{\n.*?^\}\n", SCRIPT, re.S | re.M)
    if not m:
        raise AssertionError(f"{name} is not in steam-launch.sh")
    return m.group(0)


def bash(code, env=None, stdin=""):
    with tempfile.TemporaryDirectory() as tmp:
        # sleep returns at once: the waits are counted, not slept.
        sleep = Path(tmp, "sleep")
        sleep.write_text("#!/bin/sh\n")
        sleep.chmod(0o755)
        run_env = dict(os.environ, PATH=f"{tmp}:{os.environ['PATH']}", **(env or {}))
        return subprocess.run(
            ["bash", "-c", code], env=run_env, input=stdin, capture_output=True, text=True, check=False
        )


def line(text, app=APP):
    return f"[2026-12-15 12:59:56] [AppID {app}] {text}\n"


# What Steam logs once signed in: its look at the app's cloud saves, then the download of the
# saves that changed. A launch at the end of the look cancelled that download.
EVAL = line("Starting sync (eval,)") + line("Need to sync from local change number '0' to global change number '53' (full), but not attempting now") + line("Eval complete")
# A look that found the saves up to date.
EVAL_SYNCED = line("Starting sync (init,eval,)") + line("Init cache request complete") + line("Eval complete")
DOWNLOAD = line("Starting sync (down,)") + line("Attempting to sync from local change number '0' to global change number '53' (full)")
SYNCED = line("Download complete, result OK") + line("Successfully synced to ChangeNumber 53")


class CloudState(unittest.TestCase):
    def state(self, log, start=1, app=APP):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp, "cloud_log.txt")
            path.write_text(log)
            done = bash(function("cloud_state") + f'cloud_state "{path}" {start} {app}')
            self.assertEqual(done.returncode, 0, done.stderr)
            return done.stdout.strip()

    def test_nothing_before_steam_looks_at_the_app(self):
        self.assertEqual(self.state(""), "none")
        self.assertEqual(self.state(EVAL, app="241100"), "none")

    def test_a_download_after_the_look_is_a_sync_that_runs(self):
        self.assertEqual(self.state(EVAL), "pending")
        self.assertEqual(self.state(EVAL + DOWNLOAD), "busy")
        self.assertEqual(self.state(EVAL + DOWNLOAD + SYNCED), "idle")

    def test_a_look_that_found_nothing_to_download_is_idle(self):
        self.assertEqual(self.state(EVAL_SYNCED), "idle")

    def test_lines_of_an_earlier_session_are_not_read(self):
        earlier = EVAL + DOWNLOAD
        start = len(earlier.splitlines()) + 1
        self.assertEqual(self.state(earlier, start), "none")

    def test_a_log_started_anew_is_read_whole(self):
        self.assertEqual(self.state(EVAL + DOWNLOAD, 1000), "busy")


class WaitCloud(unittest.TestCase):
    def wait(self, log, seconds=5):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp, "cloud_log.txt")
            path.write_text(log)
            code = function("cloud_state") + function("wait_cloud") + f'wait_cloud "{path}" 1 {APP} {seconds}'
            return bash(code).returncode

    # The race: the look ended and the download began in the second the launch went.
    def test_a_running_download_is_waited_out(self):
        self.assertNotEqual(self.wait(EVAL + DOWNLOAD), 0)

    def test_settled_saves_launch(self):
        self.assertEqual(self.wait(EVAL_SYNCED), 0)
        self.assertEqual(self.wait(EVAL + DOWNLOAD + SYNCED), 0)

    # The race again: the look found saves to download, and the launch went in the second
    # Steam's own download began. The download is waited for first.
    def test_a_download_the_look_found_is_waited_for(self):
        self.assertNotEqual(self.wait(EVAL, seconds=5), 0)

    # A download Steam does not start by itself is left to the launch.
    def test_a_download_steam_never_starts_is_left_to_the_launch(self):
        self.assertEqual(self.wait(EVAL, seconds=10), 0)

    def test_an_app_steam_never_looks_at_launches_in_the_end(self):
        self.assertNotEqual(self.wait("", seconds=3), 0)

    # Settled saves launch after one look a quarter of a second after the first, not two seconds.
    def test_settled_saves_launch_within_a_quarter_second(self):
        with tempfile.TemporaryDirectory() as tmp:
            log = Path(tmp, "cloud_log.txt")
            log.write_text(EVAL + DOWNLOAD + SYNCED)
            slept = Path(tmp, "slept")
            sleep = Path(tmp, "sleep")
            sleep.write_text(f'#!/bin/sh\necho "$1" >>"{slept}"\n')
            sleep.chmod(0o755)
            code = function("cloud_state") + function("wait_cloud") + f'wait_cloud "{log}" 1 {APP} 60'
            done = subprocess.run(["bash", "-c", code], env=dict(os.environ, PATH=f"{tmp}:{os.environ['PATH']}"),
                                  capture_output=True, text=True, check=False)
            self.assertEqual(done.returncode, 0, done.stderr)
            self.assertEqual(slept.read_text().split(), ["0.25"])

    def test_the_launch_comes_after_the_wait(self):
        self.assertLess(SCRIPT.index('wait_cloud "$cloud_log"'), SCRIPT.index('-applaunch "$app_id"'))


class StartsFast(unittest.TestCase):
    # A var/ outside the runtime's mount made pressure-vessel copy the runtime at each launch.
    def test_the_runtime_keeps_var_in_its_own_folder(self):
        self.assertIn("unset PRESSURE_VESSEL_VARIABLE_DIR", SCRIPT)
        self.assertNotIn("PRESSURE_VESSEL_VARIABLE_DIR=", SCRIPT)


class SignsInAtOnce(unittest.TestCase):
    # Steam waited 10 s for NetworkManager before it signed in.
    def test_networkmanager_answers_on_the_session_bus(self):
        bus = SCRIPT[SCRIPT.index("if dbus-daemon"):]
        bus = bus[: bus.index("else\n")]
        self.assertIn("/opt/pixel-cloud/networkmanager.py &", bus)


class LaunchTurnedDown(unittest.TestCase):
    RELEASE = f"[2026-12-15 13:01:04] ReleaseSession: appID {APP} session fe2dbab3db77ef33 released, 0 left\n"

    def turned_down(self, log, ran):
        with tempfile.TemporaryDirectory() as tmp:
            marker = Path(tmp, "ran")
            if ran:
                marker.touch()
            code = f'app_id={APP}; ran="{marker}"\n' + function("launch_turned_down") + "launch_turned_down"
            return bash(code, stdin=log).returncode == 0

    def test_a_session_ended_before_the_game_ran_is_turned_down(self):
        self.assertTrue(self.turned_down(f"[x] StartSession: appID {APP} session fe2dbab3db77ef33\n" + self.RELEASE, ran=False))

    def test_a_secondary_session_released_while_the_game_starts_is_not(self):
        log = (
            f"[x] StartSession: appID {APP} session 2aba6cff7e152e57\n"
            f"[x] StartSession: appID {APP} added secondary session aa48b6d9280a9a2b to session 2aba6cff7e152e57\n"
            f"[x] ReleaseSession: appID {APP} session aa48b6d9280a9a2b released, 1 left\n"
        )
        self.assertFalse(self.turned_down(log, ran=False))

    def test_the_last_session_after_a_secondary_one_is_turned_down(self):
        log = f"[x] ReleaseSession: appID {APP} session aa48b6d9280a9a2b released, 1 left\n" + self.RELEASE
        self.assertTrue(self.turned_down(log, ran=False))

    def test_the_end_of_a_game_that_ran_is_not(self):
        self.assertFalse(self.turned_down(self.RELEASE, ran=True))

    def test_another_app_is_not_this_one(self):
        self.assertFalse(self.turned_down(self.RELEASE.replace(APP, "8929700"), ran=False))

    def test_the_session_ends_with_steam(self):
        watcher = SCRIPT[SCRIPT.index("if launch_turned_down"):]
        watcher = watcher[: watcher.index("fi\n")]
        self.assertIn("shut_down", watcher)
        self.assertIn("sign_out", watcher)


if __name__ == "__main__":
    unittest.main()
