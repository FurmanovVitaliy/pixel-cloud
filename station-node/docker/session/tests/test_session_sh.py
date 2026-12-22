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
        for element in ("vah264enc", "pipewiresrc"):
            self.assertIn(element, encode)
        # H.265 and AV1, where the GPU has them (VaBranches).
        for encoder in ("vah265enc", "vaav1enc"):
            self.assertIn(encoder, function("va_branches"))
        self.assertNotIn("x264enc", encode)

    def test_the_capture_never_waits_for_the_encoders(self):
        # An encoder behind blocked pipewiresrc, and gamescope's stream ran out of buffers.
        encode = SCRIPT.split('if [ "$MEDIA_DRIVER" = "software" ]; then')[2].split("\nelse\n", 1)[1]
        after_capture = encode.split("pipewiresrc name=capture", 1)[1].split("\n", 2)[1]
        self.assertIn("! queue", after_capture)
        self.assertIn("leaky=downstream", after_capture)


ENCODERS = Path(__file__).resolve().parent.parent / "va-encoders.sh"


class VaEncoders(unittest.TestCase):
    # va-encoders.sh names the codecs whose VA-API encoder GStreamer has: the va plugin registers
    # none the driver cannot encode, as vaav1enc on a GPU without AV1 encoding.
    def run_with(self, elements):
        with tempfile.TemporaryDirectory() as tmp:
            inspect = Path(tmp, "gst-inspect-1.0")
            inspect.write_text(
                "#!/bin/sh\n"
                '[ "$1" = --exists ] || exit 2\n'
                f'case " {" ".join(elements)} " in *" $2 "*) exit 0 ;; esac\n'
                "exit 1\n"
            )
            inspect.chmod(0o755)
            env = dict(os.environ, PATH=f"{tmp}:{os.environ['PATH']}")
            done = subprocess.run(["bash", str(ENCODERS)], env=env, capture_output=True, text=True, check=False)
            self.assertEqual(done.returncode, 0, done.stderr)
            return done.stdout.strip()

    def test_all_three(self):
        self.assertEqual(self.run_with(["vah264enc", "vah265enc", "vaav1enc"]), "h264,h265,av1")

    def test_a_gpu_without_av1(self):
        self.assertEqual(self.run_with(["vah264enc", "vah265enc"]), "h264,h265")

    def test_a_gpu_with_h264_only(self):
        self.assertEqual(self.run_with(["vah264enc"]), "h264")

    def test_no_gpu(self):
        self.assertEqual(self.run_with([]), "")


class VaBranches(unittest.TestCase):
    # The pipeline is parsed whole: a branch of an encoder the GPU has not would fail it, and the
    # stream in every codec with it.
    def branches(self, encoders):
        done = subprocess.run(
            ["bash", "-c", function("va_branches") + f'va_branches "{encoders}"; echo "${{h265[*]}}|${{av1[*]}}"'],
            env=dict(os.environ, VIDEO_GOP="20", VIDEO_GOP_AV1="20", VIDEO_PKT_SIZE="1400"),
            capture_output=True, text=True, check=False,
        )
        self.assertEqual(done.returncode, 0, done.stderr)
        return done.stdout.strip().split("|")

    def test_all_three(self):
        h265, av1 = self.branches("h264,h265,av1")
        self.assertIn("vah265enc name=enc-h265", h265)
        self.assertIn("valve name=valve-h265", h265)
        self.assertIn("vaav1enc name=enc-av1", av1)
        self.assertIn("valve name=valve-av1", av1)

    def test_a_gpu_without_av1(self):
        h265, av1 = self.branches("h264,h265")
        self.assertIn("vah265enc", h265)
        self.assertEqual(av1, "")

    def test_h264_only(self):
        self.assertEqual(self.branches("h264"), ["", ""])

    def test_the_names_are_whole(self):
        # "h2650" or "av10" are not codecs it knows.
        self.assertEqual(self.branches("h264,h2650,av10"), ["", ""])

    def test_the_encoder_is_told_the_codecs_it_got(self):
        encode = SCRIPT.split('if [ "$MEDIA_DRIVER" = "software" ]; then')[2].split("\nelse\n", 1)[1]
        self.assertIn("encoders=$(/opt/pixel-cloud/va-encoders.sh)", encode)
        self.assertIn('video-encoder.py "$video_control" "$encoders"', encode)
        self.assertIn('"${h265[@]}" "${av1[@]}"', encode)
        self.assertIn("vah264enc name=enc-h264", encode)


if __name__ == "__main__":
    unittest.main()
