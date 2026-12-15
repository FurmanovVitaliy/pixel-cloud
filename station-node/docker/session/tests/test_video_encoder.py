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


class CaptureRestarts(unittest.TestCase):
    def test_a_capture_that_fails_at_once_is_not_given_up_in_a_moment(self):
        # In production pipewiresrc failed 40 ms after each start, and all the restarts went in 0.3 s.
        restarts = ve.CaptureRestarts()
        now, pauses = 0.0, []
        while (pause := restarts.pause(now)) is not None:
            pauses.append(pause)
            now += pause + 0.04
        self.assertGreaterEqual(now, ve.CAPTURE_GIVE_UP)
        self.assertEqual(pauses[:len(ve.CAPTURE_PAUSES)], list(ve.CAPTURE_PAUSES))
        self.assertEqual(set(pauses[len(ve.CAPTURE_PAUSES):]), {ve.CAPTURE_PAUSES[-1]})

    def test_it_gives_up_once_the_capture_has_kept_failing_so_long(self):
        restarts = ve.CaptureRestarts(give_up=10, steady=5, pauses=(1,))
        for now in range(0, 10, 2):
            self.assertEqual(restarts.pause(now), 1)
        self.assertIsNone(restarts.pause(10))

    def test_a_capture_that_ran_steady_begins_a_new_row(self):
        restarts = ve.CaptureRestarts(give_up=10, steady=5, pauses=(1, 2))
        self.assertEqual(restarts.pause(0), 1)
        self.assertEqual(restarts.pause(2), 2)
        self.assertEqual(restarts.pause(9), 1)
        self.assertEqual(restarts.pause(100), 1)


class FakeClock:
    def __init__(self):
        self.now = 0.0

    def __call__(self):
        return self.now

    def sleep(self, seconds):
        self.now += seconds


class FakeGst:
    """The calls restart_capture makes; the first `fails` starts of the capture fail."""

    def __init__(self, fails=0):
        self.fails, self.calls = fails, []

    def gst_element_set_state(self, element, state):
        self.calls.append(("state", element, state))

    def gst_element_get_clock(self, element):
        return "clock"

    def gst_element_set_clock(self, element, clock):
        self.calls.append(("clock", element, clock))

    def gst_object_unref(self, obj):
        pass

    def gst_element_get_base_time(self, element):
        return 42

    def gst_element_set_base_time(self, element, time):
        self.calls.append(("base", element, time))

    def gst_element_sync_state_with_parent(self, element):
        self.calls.append(("sync", element))
        if self.fails:
            self.fails -= 1
            return 0
        return 1


class StartCaptureAgain(unittest.TestCase):
    def setUp(self):
        said, ve.say = ve.say, lambda _text: None
        self.addCleanup(setattr, ve, "say", said)
        self.clock = FakeClock()

    def start(self, gst, restarts):
        return ve.start_capture_again(gst, "pipeline", "capture", restarts, clock=self.clock, sleep=self.clock.sleep)

    def test_the_capture_gets_the_pipelines_clock_and_base_time_before_it_starts(self):
        gst = FakeGst()
        self.assertTrue(self.start(gst, ve.CaptureRestarts()))
        self.assertEqual(gst.calls, [
            ("state", "capture", ve.GST_STATE_NULL),
            ("clock", "capture", "clock"),
            ("base", "capture", 42),
            ("sync", "capture"),
        ])

    def test_it_waits_a_pause_before_it_starts(self):
        self.assertTrue(self.start(FakeGst(), ve.CaptureRestarts()))
        self.assertEqual(self.clock.now, ve.CAPTURE_PAUSES[0])

    def test_a_start_that_fails_is_tried_again(self):
        gst = FakeGst(fails=2)
        self.assertTrue(self.start(gst, ve.CaptureRestarts()))
        self.assertEqual([c for c in gst.calls if c[0] == "sync"], [("sync", "capture")] * 3)

    def test_it_gives_up_when_the_capture_keeps_failing(self):
        gst = FakeGst(fails=1000)
        self.assertFalse(self.start(gst, ve.CaptureRestarts(give_up=10, steady=5, pauses=(1,))))
        self.assertEqual([c for c in gst.calls if c[0] == "sync"], [("sync", "capture")] * 10)

if __name__ == "__main__":
    unittest.main()
