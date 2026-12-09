"""python3 -I -m unittest discover -s station-node/docker/session/tests"""
import importlib.util
import json
import unittest
from pathlib import Path

spec = importlib.util.spec_from_file_location("video_encoder", Path(__file__).resolve().parent.parent / "video-encoder.py")
ve = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ve)


class MinQP(unittest.TestCase):
    def test_at_the_most_it_is_the_floor(self):
        self.assertEqual(ve.min_qp_for(25_000), ve.MIN_QP_AT_MOST)
        self.assertEqual(ve.min_qp_for(40_000), ve.MIN_QP_AT_MOST)

    def test_it_grows_as_the_bitrate_halves(self):
        self.assertEqual(ve.min_qp_for(12_500), ve.MIN_QP_AT_MOST + ve.MIN_QP_PER_HALF)
        self.assertEqual(ve.min_qp_for(6_250), ve.MIN_QP_AT_MOST + 2 * ve.MIN_QP_PER_HALF)

    def test_it_has_a_ceiling(self):
        self.assertEqual(ve.min_qp_for(100), ve.MIN_QP_MOST)


class FrameTimes(unittest.TestCase):
    def follow(self, frame_times):
        lines = []
        said, ve.say = ve.say, lines.append
        try:
            timeline = ve.Timeline(frame_times=frame_times)
            for stage in ve.STAGES:
                timeline.seen(stage, 1000, nbytes=10, rtp=1234 if stage == "sent" else None)
        finally:
            ve.say = said
        return [line for line in lines if line.startswith("frame ")]

    def test_each_frame_sent_is_told_with_its_capture_by_its_rtp_timestamp(self):
        [line] = self.follow(True)
        frame = json.loads(line[len("frame "):])
        self.assertEqual(frame["rtp"], 1234)
        self.assertLessEqual(frame["capture"], frame["sent"])

    def test_no_frame_is_told_unless_asked(self):
        self.assertEqual(self.follow(False), [])


if __name__ == "__main__":
    unittest.main()
