"""session.sh's set_default: pactl's default sink and source while wireplumber is starting."""
import os
import re
import subprocess
import tempfile
import unittest
from pathlib import Path

SCRIPT = (Path(__file__).resolve().parent.parent / "session.sh").read_text()


def function(name):
    m = re.search(r"^" + name + r"\(\) \{\n.*?^\}\n", SCRIPT, re.S | re.M)
    if not m:
        raise AssertionError(f"{name} is not in session.sh")
    return m.group(0)


class SetDefault(unittest.TestCase):
    # pactl answers "Not supported" until wireplumber is ready: the first refusals are waited out,
    # not taken for the session's failure.
    def run_with_pactl_failing(self, failures):
        with tempfile.TemporaryDirectory() as tmp:
            count = Path(tmp, "count")
            count.write_text("0")
            pactl = Path(tmp, "pactl")
            pactl.write_text(
                "#!/bin/sh\n"
                f'n=$(cat "{count}"); echo $((n + 1)) > "{count}"\n'
                f'[ "$n" -ge {failures} ] || {{ echo "Failure: Not supported" >&2; exit 1; }}\n'
            )
            pactl.chmod(0o755)
            sleep = Path(tmp, "sleep")
            sleep.write_text("#!/bin/sh\n")
            sleep.chmod(0o755)
            env = dict(os.environ, PATH=f"{tmp}:{os.environ['PATH']}")
            done = subprocess.run(
                ["bash", "-c", function("set_default") + 'set_default set-default-sink sink'],
                env=env, capture_output=True, text=True, check=False,
            )
            return done.returncode, int(count.read_text())

    def test_a_few_refusals_are_waited_out(self):
        code, calls = self.run_with_pactl_failing(3)
        self.assertEqual(code, 0)
        self.assertEqual(calls, 4)

    def test_it_gives_up_in_the_end(self):
        code, _ = self.run_with_pactl_failing(1000)
        self.assertNotEqual(code, 0)


class MediaDriver(unittest.TestCase):
    # The home stations' sessions encode on the GPU: the CPU path is the demo station's, chosen
    # only by MEDIA_DRIVER=software, and a session without the variable keeps gamescope and VA-API.
    def test_vaapi_is_the_default(self):
        self.assertIn('MEDIA_DRIVER="${MEDIA_DRIVER:-vaapi}"', SCRIPT)

    def test_the_software_path_is_chosen_only_by_name(self):
        branches = re.findall(r'if \[ "\$MEDIA_DRIVER" = "(\w+)" \]; then', SCRIPT)
        self.assertEqual(branches, ["software", "software"])

    def test_the_gpu_path_keeps_gamescope_and_the_va_encoders(self):
        gpu = SCRIPT.split('if [ "$MEDIA_DRIVER" = "software" ]; then')
        self.assertEqual(len(gpu), 3)
        capture, encode = gpu[1].split("\nelse\n", 1)[1], gpu[2].split("\nelse\n", 1)[1]
        self.assertIn("gamescope --backend headless", capture)
        for encoder in ("vah264enc", "vah265enc", "vaav1enc", "pipewiresrc"):
            self.assertIn(encoder, encode)
        self.assertNotIn("x264enc", encode)

    def test_the_capture_never_waits_for_the_encoders(self):
        # An encoder behind blocked pipewiresrc, and gamescope's stream ran out of buffers.
        encode = SCRIPT.split('if [ "$MEDIA_DRIVER" = "software" ]; then')[2].split("\nelse\n", 1)[1]
        after_capture = encode.split("pipewiresrc name=capture", 1)[1].split("\n", 2)[1]
        self.assertIn("! queue", after_capture)
        self.assertIn("leaky=downstream", after_capture)


if __name__ == "__main__":
    unittest.main()
