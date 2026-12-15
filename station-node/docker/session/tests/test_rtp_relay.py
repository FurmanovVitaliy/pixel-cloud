"""rtp-relay.py hands the session's RTP from loopback UDP to the station's socket."""
import importlib.util
import unittest
from pathlib import Path

spec = importlib.util.spec_from_file_location("rtp_relay", Path(__file__).resolve().parent.parent / "rtp-relay.py")
relay = importlib.util.module_from_spec(spec)
spec.loader.exec_module(relay)


class Budget(unittest.TestCase):
    # A keyframe arrives as a burst of hundreds of 1400-byte packets: a receive buffer of the
    # system's default size (some 200 KiB) dropped thousands of them a minute.
    def test_the_receive_buffer_holds_a_keyframe_burst(self):
        self.assertGreaterEqual(relay.RECEIVE_BUFFER, 4 << 20)

    def test_a_packet_waits_for_room_at_the_station_before_it_is_dropped(self):
        self.assertGreater(relay.SEND_WAIT, 0)
        self.assertLessEqual(relay.SEND_WAIT, 0.05, "a longer wait delays every packet behind it")


if __name__ == "__main__":
    unittest.main()
