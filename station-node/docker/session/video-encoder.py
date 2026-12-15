#!/usr/bin/env python3
"""Runs the session's video pipeline and lets the station steer its encoders.

Usage: video-encoder.py <control socket or ""> <codecs, comma-separated> <pipeline, as for gst-launch-1.0>

gst-launch-1.0 cannot change an encoder that is running. This does the same job and, when a
socket is named, connects to it (the station listens on it, as for text-input.py) and takes
lines:

    bitrate <kbit/s>   the encoders' bitrate, and vah265enc's min-qp by it (min_qp_for);
                       vah265enc and vaav1enc take it from the next frame,
                       vah264enc starts anew with a key frame
    keyframe           the next frame is a key frame
    codec <name>       the frames go to that codec's encoder from now on, from a key frame
    fps <n>            the frames per second the encoders get, n up to the pipeline's own;
                       vah265enc takes it from the next frame,
                       vah264enc and vaav1enc start anew with a key frame

Each codec has an encoder named "enc-<codec>" behind a valve named "valve-<codec>"; the first
codec named on the command line gets the frames from the start, the others none. All start at
VIDEO_BITRATE. The frame rate is the caps of a capsfilter named "fps" after a videorate named
"rate"; before videorate a grid of its own keeps a frame per slot (FrameGrid). The
pipeline's end, or its error, ends this process and with it the session, except an error of the
element named "capture": it starts again after a pause, until it has kept failing for
CAPTURE_GIVE_UP seconds (CaptureRestarts).

Each line it writes starts with the time (UTC, to the millisecond), and each key frame an
encoder gives is written with its size: a key frame is many times an ordinary one, and what
asked for it is the line before it, or the browser.

Each frame is followed through the pipeline: out of "capture" (pipewiresrc), out of
"fps", out of "enc-<codec>" and out of "pay-<codec>", where its RTP timestamp is known. Once a
second a "frames" line sums the second; a frame later than 1.5 times the usual interval at any
of them is a "frame late" line with its times at each, so the station's and the browser's lines
of the same frame meet on the RTP timestamp. With VIDEO_FRAME_TIMES=1 (the stream bench's image)
each frame sent is a "frame" line too: its RTP timestamp, capture and sent times, for the delay
from capture to the screen.
"""
import json
import ctypes
import math
import os
import socket
import sys
import threading
import time

GST_STATE_NULL, GST_STATE_PLAYING = 1, 4
GST_STATE_CHANGE_FAILURE = 0
GST_MESSAGE_EOS = 1 << 0
GST_MESSAGE_ERROR = 1 << 1
GST_CLOCK_TIME_NONE = 0xFFFFFFFFFFFFFFFF
POLL_NS = 200_000_000
GST_PAD_PROBE_TYPE_BUFFER = 1 << 4
GST_PAD_PROBE_TYPE_BUFFER_LIST = 1 << 5
GST_PAD_PROBE_TYPE_EVENT_DOWNSTREAM = 1 << 6
GST_PAD_PROBE_TYPE_EVENT_UPSTREAM = 1 << 7
GST_BUFFER_FLAG_DELTA_UNIT = 1 << 13  # GST_MINI_OBJECT_FLAG_LAST << 9
GST_PAD_PROBE_DROP, GST_PAD_PROBE_OK = 0, 1
GST_EVENT_RECONFIGURE = (240 << 8) | 1  # GST_EVENT_MAKE_TYPE(240, UPSTREAM)
GST_EVENT_EOS = (110 << 8) | (1 << 1) | (1 << 2) | (1 << 3)  # GST_EVENT_MAKE_TYPE(110, DOWNSTREAM | SERIALIZED | STICKY)
GST_EVENT_TYPE_OFFSET = 64  # GstEvent.type, after its GstMiniObject on 64-bit
GST_MESSAGE_SRC_OFFSET = 80  # GstMessage.src, after its GstMiniObject, type and timestamp on 64-bit
GST_BUFFER_PTS_OFFSET = 72  # GstBuffer.pts, after its GstMiniObject and pool on 64-bit
GST_CLOCK_TIME_NONE_PTS = GST_CLOCK_TIME_NONE
LATE_SHARE = 1.5  # a frame this many usual intervals after the last one is late
MOST_LATE = 30  # late frames written a second
WAIT_MS = 300  # a frame waiting longer at a stage was dropped there: a codec switch
STAGES = ("capture", "fps", "encoded", "sent")
PROBE = ctypes.CFUNCTYPE(ctypes.c_int, ctypes.c_void_p, ctypes.c_void_p, ctypes.c_void_p)

MIN_BITRATE, MAX_BITRATE = 100, 200_000  # kbit/s: what a line may ask for at all
MIN_FPS, MAX_FPS = 10, 240  # what a line may ask for at all; the station asks no more than the session's own
# A capture that keeps failing this long, no start of it lasting CAPTURE_STEADY seconds, has lost
# gamescope for good. Each start waits a pause first, longer the more it fails in a row: one that
# fails at once would otherwise spend the restarts before gamescope's stream is back.
CAPTURE_GIVE_UP, CAPTURE_STEADY = 30.0, 5.0
CAPTURE_PAUSES = (0.1, 0.25, 0.5, 1.0, 2.0)


# vah265enc's min-qp by the bitrate: on AMD's VCN nothing else bounds an I-frame — a scene
# cut at min-qp 1 was 1.4 MB at 25 Mbit/s, hundreds of packets lost on a path with room; at 20 it
# was 390 KB and no freeze. An I-frame of the same QP is the same size at any
# bitrate, so the lower the bitrate the higher the floor: six more QP halve a frame, and the floor
# rises MIN_QP_PER_HALF each time the bitrate halves under MIN_QP_BITRATE, up to MIN_QP_MOST. Set on
# the fly it reaches the VCN only through patches/gst-va-h265-live-min-qp.patch (until then
# the floor the encoder opened with held all session). At 25 Mbit/s 24, not 20: at 20 a measured
# clip's worst scene cut is ~740 KB, 240 ms of the path.
MIN_QP_AT_MOST, MIN_QP_BITRATE, MIN_QP_PER_HALF, MIN_QP_MOST = 24, 25_000, 4, 40


def min_qp_for(kbps: int) -> int:
    halves = math.log2(MIN_QP_BITRATE / kbps) if kbps < MIN_QP_BITRATE else 0
    return min(MIN_QP_MOST, round(MIN_QP_AT_MOST + MIN_QP_PER_HALF * halves))


class GError(ctypes.Structure):
    _fields_ = [("domain", ctypes.c_uint32), ("code", ctypes.c_int), ("message", ctypes.c_char_p)]


def load():
    gst = ctypes.CDLL("libgstreamer-1.0.so.0")
    video = ctypes.CDLL("libgstvideo-1.0.so.0")
    gst.gst_init.argtypes = [ctypes.c_void_p, ctypes.c_void_p]
    gst.gst_parse_launch.argtypes = [ctypes.c_char_p, ctypes.POINTER(ctypes.POINTER(GError))]
    gst.gst_parse_launch.restype = ctypes.c_void_p
    gst.gst_bin_get_by_name.argtypes = [ctypes.c_void_p, ctypes.c_char_p]
    gst.gst_bin_get_by_name.restype = ctypes.c_void_p
    gst.gst_element_set_state.argtypes = [ctypes.c_void_p, ctypes.c_int]
    gst.gst_element_set_state.restype = ctypes.c_int
    gst.gst_element_get_bus.argtypes = [ctypes.c_void_p]
    gst.gst_element_get_bus.restype = ctypes.c_void_p
    gst.gst_bus_timed_pop_filtered.argtypes = [ctypes.c_void_p, ctypes.c_uint64, ctypes.c_int]
    gst.gst_bus_timed_pop_filtered.restype = ctypes.c_void_p
    gst.gst_message_parse_error.argtypes = [
        ctypes.c_void_p, ctypes.POINTER(ctypes.POINTER(GError)), ctypes.POINTER(ctypes.c_char_p)]
    gst.gst_util_set_object_arg.argtypes = [ctypes.c_void_p, ctypes.c_char_p, ctypes.c_char_p]
    gst.gst_element_send_event.argtypes = [ctypes.c_void_p, ctypes.c_void_p]
    gst.gst_element_send_event.restype = ctypes.c_int
    gst.gst_element_get_static_pad.argtypes = [ctypes.c_void_p, ctypes.c_char_p]
    gst.gst_element_get_static_pad.restype = ctypes.c_void_p
    gst.gst_pad_add_probe.argtypes = [ctypes.c_void_p, ctypes.c_int, PROBE, ctypes.c_void_p, ctypes.c_void_p]
    gst.gst_pad_add_probe.restype = ctypes.c_ulong
    gst.gst_pad_probe_info_get_event.argtypes = [ctypes.c_void_p]
    gst.gst_pad_probe_info_get_event.restype = ctypes.c_void_p
    gst.gst_pad_probe_info_get_buffer.argtypes = [ctypes.c_void_p]
    gst.gst_pad_probe_info_get_buffer.restype = ctypes.c_void_p
    gst.gst_buffer_get_flags.argtypes = [ctypes.c_void_p]
    gst.gst_buffer_get_flags.restype = ctypes.c_uint
    gst.gst_buffer_get_size.argtypes = [ctypes.c_void_p]
    gst.gst_buffer_get_size.restype = ctypes.c_size_t
    gst.gst_pad_probe_info_get_buffer_list.argtypes = [ctypes.c_void_p]
    gst.gst_pad_probe_info_get_buffer_list.restype = ctypes.c_void_p
    gst.gst_buffer_list_get.argtypes = [ctypes.c_void_p, ctypes.c_uint]
    gst.gst_buffer_list_get.restype = ctypes.c_void_p
    gst.gst_buffer_list_length.argtypes = [ctypes.c_void_p]
    gst.gst_buffer_list_length.restype = ctypes.c_uint
    gst.gst_buffer_extract.argtypes = [ctypes.c_void_p, ctypes.c_size_t, ctypes.c_void_p, ctypes.c_size_t]
    gst.gst_buffer_extract.restype = ctypes.c_size_t
    gst.gst_event_new_reconfigure.restype = ctypes.c_void_p
    gst.gst_event_new_eos.restype = ctypes.c_void_p
    gst.gst_element_sync_state_with_parent.argtypes = [ctypes.c_void_p]
    gst.gst_element_get_clock.argtypes = [ctypes.c_void_p]
    gst.gst_element_get_clock.restype = ctypes.c_void_p
    gst.gst_element_set_clock.argtypes = [ctypes.c_void_p, ctypes.c_void_p]
    gst.gst_element_get_base_time.argtypes = [ctypes.c_void_p]
    gst.gst_element_get_base_time.restype = ctypes.c_uint64
    gst.gst_element_set_base_time.argtypes = [ctypes.c_void_p, ctypes.c_uint64]
    gst.gst_object_unref.argtypes = [ctypes.c_void_p]
    gst.gst_system_clock_obtain.restype = ctypes.c_void_p
    gst.gst_pipeline_use_clock.argtypes = [ctypes.c_void_p, ctypes.c_void_p]
    gst.gst_element_sync_state_with_parent.restype = ctypes.c_int
    gst.gst_mini_object_unref.argtypes = [ctypes.c_void_p]
    video.gst_video_event_new_upstream_force_key_unit.argtypes = [ctypes.c_uint64, ctypes.c_int, ctypes.c_uint]
    video.gst_video_event_new_upstream_force_key_unit.restype = ctypes.c_void_p
    return gst, video


def say(text: str) -> None:
    now = time.time()
    print(f"{time.strftime('%H:%M:%S', time.gmtime(now))}.{int(now * 1000) % 1000:03d} {text}", file=sys.stderr, flush=True)


class FrameGrid:
    """Keeps a frame for each slot of the stream's rate, on the frames' own PTS.

    videorate's drop-only grid counts its slots from the stream's start: when the capture stops for
    a load (7-8 s), the grid is that far behind, and videorate lets every frame through until it
    catches up: 120 a second, 700 frames over 15-23 s. This grid is never more than
    half a slot behind the last frame kept, so it starts again with the first frame after a stop.
    A frame up to a quarter of a slot early, and no more than 4 ms, still takes its slot: the
    capture's PTS wobble, under half the capture's own interval at 120 Hz.
    """

    def __init__(self, fps: int):
        self.set_fps(fps)
        self.next = None  # the PTS from which the next slot's frame is kept, ns

    def set_fps(self, fps: int) -> None:
        self.interval = 1e9 / fps
        self.early = min(self.interval / 4, 4e6)

    def keep(self, pts: int) -> bool:
        if self.next is not None and pts < self.next - self.early:
            return False
        nxt = pts if self.next is None else self.next
        self.next = max(nxt + self.interval, pts + self.interval / 2)
        return True


def thin_frames(gst, pipeline, grid: FrameGrid):
    """Drops the frames FrameGrid does not keep, as they come into the videorate named "rate";
    returns what must outlive the pipeline."""
    def frame(_pad, info, _data):
        buffer = gst.gst_pad_probe_info_get_buffer(info)
        if not buffer:
            return GST_PAD_PROBE_OK
        pts = ctypes.c_uint64.from_address(buffer + GST_BUFFER_PTS_OFFSET).value
        if pts == GST_CLOCK_TIME_NONE_PTS or grid.keep(pts):
            return GST_PAD_PROBE_OK
        return GST_PAD_PROBE_DROP

    callback = PROBE(frame)
    element = gst.gst_bin_get_by_name(pipeline, b"rate")
    pad = gst.gst_element_get_static_pad(element, b"sink") if element else None
    if not pad:
        say("the frames are not thinned before videorate: no \"rate\"; after a stop it lets the capture's rate through")
        return None
    gst.gst_pad_add_probe(pad, GST_PAD_PROBE_TYPE_BUFFER, callback, None, None)
    return callback


class Encoders:
    def __init__(self, gst, video, codecs, fps=None, grid=None):
        # codecs: name -> (encoder, valve); the first one is on. fps: the capsfilter of the frame
        # rate, or None for a pipeline without one; grid: the FrameGrid before it.
        self.gst, self.video, self.codecs, self.fps, self.grid = gst, video, codecs, fps, grid
        self.active = next(iter(codecs))
        self.keyframes = 0
        self.lock = threading.Lock()

    def set_bitrate(self, kbps: int) -> None:
        for name, (encoder, _) in self.codecs.items():
            self.gst.gst_util_set_object_arg(encoder, b"bitrate", str(kbps).encode())
            # The image's vah265enc takes it from the next frame, as the bitrate (its patch).
            if name == "h265":
                self.gst.gst_util_set_object_arg(encoder, b"min-qp", str(min_qp_for(kbps)).encode())

    def keyframe(self) -> None:
        self.keyframes += 1
        event = self.video.gst_video_event_new_upstream_force_key_unit(GST_CLOCK_TIME_NONE, 1, self.keyframes)
        self.gst.gst_element_send_event(self.codecs[self.active][0], event)

    def use(self, codec: str) -> None:
        if codec == self.active:
            return
        # The new encoder's first frames must not lean on frames it encoded long ago.
        self.gst.gst_util_set_object_arg(self.codecs[self.active][1], b"drop", b"true")
        self.active = codec
        self.keyframe()
        self.gst.gst_util_set_object_arg(self.codecs[codec][1], b"drop", b"false")
        say(f"codec {codec}")

    def set_fps(self, fps: int) -> None:
        # The grid and videorate drop frames to the new rate; upstream never hears of it (keep_source).
        # The new caps reach the encoders: vah265enc takes the rate without a new sequence.
        if self.grid:
            self.grid.set_fps(fps)
        self.gst.gst_util_set_object_arg(self.fps, b"caps", f"video/x-raw,framerate={fps}/1".encode())

    def command(self, line: str) -> None:
        with self.lock:
            self._command(line)

    def _command(self, line: str) -> None:
        words = line.split()
        if words == ["keyframe"]:
            self.keyframe()
            say("key frame asked")
        elif len(words) == 2 and words[0] == "codec" and words[1] in self.codecs:
            self.use(words[1])
        elif len(words) == 2 and words[0] == "bitrate" and words[1].isdigit():
            kbps = int(words[1])
            if MIN_BITRATE <= kbps <= MAX_BITRATE:
                self.set_bitrate(kbps)
                say(f"bitrate {kbps} kbit/s min-qp {min_qp_for(kbps)}")
        elif len(words) == 2 and words[0] == "fps" and words[1].isdigit() and self.fps:
            fps = int(words[1])
            if MIN_FPS <= fps <= MAX_FPS:
                self.set_fps(fps)
                say(f"fps {fps}")


def event_type(event) -> int:
    return ctypes.c_int.from_address(event + GST_EVENT_TYPE_OFFSET).value


def keep_source(gst, pipeline):
    """Stops reconfigure events at the element named "frames", the split between the codecs, and
    at the one named "rate", the videorate before the frame rate's capsfilter.

    A codec's branch that starts getting frames, or a new frame rate, asks upstream to
    reconfigure, and pipewiresrc answers any such request by reconnecting to gamescope's node:
    the picture stops for seconds. videorate takes the new rate on its own side (the request
    marks its source pad), and what comes into it never changes, so nothing above it needs to
    hear of it.
    """
    probe_event = gst.gst_event_new_reconfigure()
    known = event_type(probe_event) == GST_EVENT_RECONFIGURE

    gst.gst_mini_object_unref(probe_event)

    def drop(_pad, info, _data):
        event = gst.gst_pad_probe_info_get_event(info)
        return GST_PAD_PROBE_DROP if event and event_type(event) == GST_EVENT_RECONFIGURE else GST_PAD_PROBE_OK

    callback = PROBE(drop)
    for name in (b"frames", b"rate"):
        element = gst.gst_bin_get_by_name(pipeline, name)
        pad = gst.gst_element_get_static_pad(element, b"sink") if element else None
        if not known or not pad:
            say(f"reconfigure events are not held back at {name.decode()}: a codec or frame rate switch may stop the picture")
            continue
        gst.gst_pad_add_probe(pad, GST_PAD_PROBE_TYPE_EVENT_UPSTREAM, callback, None, None)
    return callback  # kept alive by the caller: GStreamer calls it for as long as the pipeline runs


class CaptureRestarts:
    """When the capture starts again after an error: after a pause, longer the more it fails in a
    row, and no more once it has kept failing for `give_up` seconds. A failure `steady` seconds or
    more after the last start begins a new row.

    pipewiresrc fails when gamescope's stream stalls, as it does while a game compiles its shaders
    on every core: gamescope stops for seconds, and its stream errors, again and again as soon as
    the capture is back. gamescope is still there, and the capture reconnects to it once the
    stream is. One that keeps failing has lost it for good.
    """

    def __init__(self, give_up: float = CAPTURE_GIVE_UP, steady: float = CAPTURE_STEADY, pauses=CAPTURE_PAUSES):
        self.give_up, self.steady, self.pauses = give_up, steady, pauses
        self.first = self.last = None
        self.row = 0

    def pause(self, now: float) -> float | None:
        """The pause before the capture starts again, None when it does not."""
        if self.last is None or now - self.last >= self.steady:
            self.first, self.row = now, 0
        if now - self.first >= self.give_up:
            return None
        pause = self.pauses[min(self.row, len(self.pauses) - 1)]
        self.row += 1
        self.last = now + pause
        return pause


def hold_capture_eos(gst, capture):
    """Keeps the EOS the capture sends when it fails from the rest of the pipeline: the encoders and
    the sink would end the stream on it, and the capture that starts again would have nowhere to
    go. Returns what must outlive the pipeline, None when the EOS goes through."""
    probe_event = gst.gst_event_new_eos()
    known = event_type(probe_event) == GST_EVENT_EOS
    gst.gst_mini_object_unref(probe_event)

    pad = gst.gst_element_get_static_pad(capture, b"src") if capture else None
    if not known or not pad:
        say("the capture's end is not held back: a failed capture ends the session")
        return None

    def drop(_pad, info, _data):
        event = gst.gst_pad_probe_info_get_event(info)
        return GST_PAD_PROBE_DROP if event and event_type(event) == GST_EVENT_EOS else GST_PAD_PROBE_OK

    callback = PROBE(drop)
    gst.gst_pad_add_probe(pad, GST_PAD_PROBE_TYPE_EVENT_DOWNSTREAM, callback, None, None)
    return callback


def use_system_clock(gst, pipeline) -> None:
    """Runs the pipeline on the system clock. Left to choose, it takes the one pipewiresrc
    provides, and that one stops with the capture: once it starts again, the pipeline's time stands
    still and every frame has the same timestamp."""
    clock = gst.gst_system_clock_obtain()
    gst.gst_pipeline_use_clock(pipeline, clock)
    gst.gst_object_unref(clock)


def message_source(message) -> int:
    return ctypes.c_void_p.from_address(message + GST_MESSAGE_SRC_OFFSET).value or 0


def restart_capture(gst, pipeline, capture) -> bool:
    """Stops the capture and starts it with the pipeline's state: pipewiresrc connects to
    gamescope's node again. The elements after it keep running.

    An element in NULL has no clock, and starting it alone gives it none: do-timestamp then
    stamps every frame with one time, and the grid drops them all. It gets the pipeline's clock
    (the system's, use_system_clock) and base time back first, so its frames go on from the
    running time."""
    gst.gst_element_set_state(capture, GST_STATE_NULL)
    clock = gst.gst_element_get_clock(pipeline)
    if clock:
        gst.gst_element_set_clock(capture, clock)
        gst.gst_object_unref(clock)
    gst.gst_element_set_base_time(capture, gst.gst_element_get_base_time(pipeline))
    return bool(gst.gst_element_sync_state_with_parent(capture))


def start_capture_again(gst, pipeline, capture, restarts: CaptureRestarts, clock=time.monotonic, sleep=time.sleep) -> bool:
    """Starts the capture again, after the pause restarts gives, for as long as it gives one;
    False when it no longer does."""
    while (pause := restarts.pause(clock())) is not None:
        sleep(pause)
        say("starting the capture again")
        if restart_capture(gst, pipeline, capture):
            return True
    say("the capture is not started again")
    return False


def watch_key_frames(gst, codecs):
    """Writes each key frame the encoders give, with its size."""

    def seen(_pad, info, name):
        buffer = gst.gst_pad_probe_info_get_buffer(info)
        if buffer and not gst.gst_buffer_get_flags(buffer) & GST_BUFFER_FLAG_DELTA_UNIT:
            say(f"key frame {ctypes.cast(name, ctypes.c_char_p).value.decode()} {gst.gst_buffer_get_size(buffer) / 1024:.1f} KB")
        return GST_PAD_PROBE_OK

    callback = PROBE(seen)
    names = []
    for name, (encoder, _) in codecs.items():
        pad = gst.gst_element_get_static_pad(encoder, b"src")
        if not pad:
            say(f"key frames of {name} are not written: its encoder has no src pad")
            continue
        names.append(ctypes.create_string_buffer(name.encode()))
        gst.gst_pad_add_probe(pad, GST_PAD_PROBE_TYPE_BUFFER, callback, ctypes.cast(names[-1], ctypes.c_void_p), None)
    return callback, names  # kept alive by the caller, as keep_source's


def quantiles(values):
    """The median, the 95th percentile and the most of the values, in ms to a tenth."""
    if not values:
        return None
    ordered = sorted(values)
    at = lambda share: ordered[min(len(ordered) - 1, int(share * len(ordered)))]
    return [round(at(0.5), 1), round(at(0.95), 1), round(ordered[-1], 1)]


class Timeline:
    """Follows each frame through the pipeline's stages by its PTS.

    The probes run on the pipeline's own threads; the times are the host's wall clock in ms, the
    station's too, so the station's lines of a frame compare with these.
    """

    def __init__(self, frame_times: bool = False):
        self.frame_times = frame_times
        self.lock = threading.Lock()
        self.frames = {}  # pts after "fps" -> {stage: ms, "late": [[stage, gap]], "bytes": n, "rtp": ts}
        # videorate puts the frames it keeps on its own grid of PTS: a frame out of "fps" is the
        # capture nearest its PTS.
        self.captures = {}  # capture pts -> ms
        self.out_pts = {}  # stage -> the PTS of the last buffer out of it
        self.late_written = 0  # this second
        self.last = dict.fromkeys(STAGES)  # the last frame's time at each stage
        self.usual = dict.fromkeys(STAGES)  # the median interval of the last second
        self.gaps = {stage: [] for stage in STAGES}
        self.delays = {"encode": [], "pay": []}
        self.most_bytes = 0
        self.key_frames = 0

    def seen(self, stage: str, pts: int, nbytes: int = 0, key: bool = False, rtp=None) -> None:
        now = time.time() * 1000
        with self.lock:
            if stage == "capture":
                frame = {}
                self.captures[pts] = now
            elif stage == "fps":
                frame = self.frames.setdefault(pts, {})
                if self.captures:
                    frame["capture"] = self.captures[min(self.captures, key=lambda p: abs(p - pts))]
            else:
                # The VA encoders put their PTS 1000 hours on and on their own grid: a frame out of
                # an encoder or a payloader is the oldest that passed the stage before and not this
                # one, as without B-frames they come out in the order they went in. A buffer of the
                # PTS just seen is a later packet of the same frame.
                if pts == self.out_pts.get(stage):
                    return
                self.out_pts[stage] = pts
                before = STAGES[STAGES.index(stage) - 1]
                waiting = [p for p, f in self.frames.items() if before in f and stage not in f and now - f[before] < WAIT_MS]
                if not waiting:
                    return  # a frame not followed: the other codec's branch, or one dropped
                pts = min(waiting)
                frame = self.frames[pts]
            frame[stage] = now
            last, usual = self.last[stage], self.usual[stage]
            self.last[stage] = now
            if last is not None:
                gap = now - last
                self.gaps[stage].append(gap)
                if usual and gap > usual * LATE_SHARE:
                    frame.setdefault("late", []).append([stage, round(gap, 1)])
            if stage == "encoded":
                frame["bytes"] = nbytes
                self.most_bytes = max(self.most_bytes, nbytes)
                self.key_frames += key
                if "capture" in frame:
                    self.delays["encode"].append(now - frame["capture"])
            if stage == "sent":
                frame["rtp"] = rtp
                if "encoded" in frame:
                    self.delays["pay"].append(now - frame["encoded"])
                if "late" in frame:
                    self.write_late(frame)
                if self.frame_times and "capture" in frame:
                    say("frame " + json.dumps({"rtp": rtp, "capture": round(frame["capture"], 1), "sent": round(now, 1)}, separators=(",", ":")))
                self.frames.pop(pts, None)
            elif stage == "capture" and "late" in frame:
                self.write_late(frame)  # videorate may drop it: written now

    def write_late(self, frame) -> None:
        # A second of a choke, or of a new capture rate, is all late frames: the first ones tell it.
        self.late_written += 1
        if self.late_written > MOST_LATE:
            return
        start = frame.get("capture", frame.get("fps"))
        times = {stage: round(frame[stage] - start, 1) for stage in STAGES if stage in frame and start is not None}
        say("frame late " + json.dumps({"rtp": frame.get("rtp"), "t": round(start or 0), "late": frame["late"],
                                         "at": times, "bytes": frame.get("bytes")}, separators=(",", ":")))

    def second(self) -> None:
        with self.lock:
            line = {stage: {"n": len(self.gaps[stage]), "gap": quantiles(self.gaps[stage])} for stage in STAGES}
            for stage in STAGES:
                q = line[stage]["gap"]
                self.usual[stage] = q[0] if q else self.usual[stage]
                self.gaps[stage] = []
            line["encode_ms"] = quantiles(self.delays["encode"])
            line["pay_ms"] = quantiles(self.delays["pay"])
            line["most_kb"] = round(self.most_bytes / 1024, 1)
            line["key_frames"] = self.key_frames
            self.delays = {"encode": [], "pay": []}
            self.most_bytes, self.key_frames, self.late_written = 0, 0, 0
            # Frames videorate dropped never reach the end: forget those over a second old.
            now = time.time() * 1000
            self.frames = {pts: f for pts, f in self.frames.items() if now - min(v for k, v in f.items() if k in STAGES) < 1000}
            self.captures = {pts: t for pts, t in self.captures.items() if now - t < 1000}
        say("frames " + json.dumps(line, separators=(",", ":")))

    def run(self) -> None:
        while True:
            time.sleep(1)
            self.second()


def follow_frames(gst, pipeline, codecs, timeline: Timeline):
    """Adds the timeline's probes; returns what must outlive the pipeline."""

    def pts_of(buffer) -> int:
        return ctypes.c_uint64.from_address(buffer + GST_BUFFER_PTS_OFFSET).value

    def probe(stage):
        def seen(_pad, info, _data):
            if ctypes.c_int.from_address(info).value & GST_PAD_PROBE_TYPE_BUFFER_LIST:
                # The payloaders push a frame's packets as one list: its first packet stands for it.
                packets = gst.gst_pad_probe_info_get_buffer_list(info)
                buffer = gst.gst_buffer_list_get(packets, 0) if packets and gst.gst_buffer_list_length(packets) else None
            else:
                buffer = gst.gst_pad_probe_info_get_buffer(info)
            if buffer:
                pts = pts_of(buffer)
                if pts != GST_CLOCK_TIME_NONE_PTS:
                    if stage == "encoded":
                        key = not gst.gst_buffer_get_flags(buffer) & GST_BUFFER_FLAG_DELTA_UNIT
                        timeline.seen(stage, pts, gst.gst_buffer_get_size(buffer), key)
                    elif stage == "sent":
                        header = (ctypes.c_ubyte * 8)()
                        if gst.gst_buffer_extract(buffer, 0, header, 8) == 8:
                            timeline.seen(stage, pts, rtp=int.from_bytes(bytes(header[4:8]), "big"))
                    else:
                        timeline.seen(stage, pts)
            return GST_PAD_PROBE_OK

        return PROBE(seen)

    kept = []
    points = [("capture", b"capture"), ("fps", b"fps")]
    points += [("encoded", f"enc-{name}".encode()) for name in codecs]
    points += [("sent", f"pay-{name}".encode()) for name in codecs]
    for stage, name in points:
        element = gst.gst_bin_get_by_name(pipeline, name)
        pad = gst.gst_element_get_static_pad(element, b"src") if element else None
        if not pad:
            say(f"frames are not followed at {name.decode()}: no such element")
            continue
        callback = probe(stage)
        kept.append(callback)
        gst.gst_pad_add_probe(pad, GST_PAD_PROBE_TYPE_BUFFER | GST_PAD_PROBE_TYPE_BUFFER_LIST, callback, None, None)
    return kept


def control(path: str, encoder: Encoders) -> None:
    while True:
        try:
            sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            sock.connect(path)
        except OSError:
            time.sleep(1)  # the station's socket is not there yet, or it went away
            continue
        try:
            for line in sock.makefile("rb"):
                encoder.command(line.decode("ascii", "replace"))
        except OSError:
            pass
        sock.close()


def main() -> int:
    control_path, names, description = sys.argv[1], sys.argv[2].split(","), " ".join(sys.argv[3:])
    gst, video = load()
    gst.gst_init(None, None)

    error = ctypes.POINTER(GError)()
    pipeline = gst.gst_parse_launch(description.encode(), ctypes.byref(error))
    if not pipeline or error:
        say(f"the pipeline is not made: {error.contents.message.decode() if error else 'no reason given'}")
        return 1
    codecs = {}
    for name in names:
        encoder = gst.gst_bin_get_by_name(pipeline, f"enc-{name}".encode())
        valve = gst.gst_bin_get_by_name(pipeline, f"valve-{name}".encode())
        if not encoder or not valve:
            say(f'the pipeline has no "enc-{name}" or "valve-{name}"')
            return 1
        codecs[name] = (encoder, valve)

    fps = int(os.environ["FPS"]) if os.environ.get("FPS", "").isdigit() else 60
    grid = FrameGrid(fps)
    thinned = thin_frames(gst, pipeline, grid)  # noqa: F841 - must outlive the pipeline
    encoder = Encoders(gst, video, codecs, gst.gst_bin_get_by_name(pipeline, b"fps"), grid)
    probe = keep_source(gst, pipeline)  # noqa: F841 - as thinned
    key_frames = watch_key_frames(gst, codecs)  # noqa: F841 - as probe
    timeline = Timeline(frame_times=os.environ.get("VIDEO_FRAME_TIMES") == "1")
    followed = follow_frames(gst, pipeline, codecs, timeline)  # noqa: F841 - as probe
    capture = gst.gst_bin_get_by_name(pipeline, b"capture")
    held = hold_capture_eos(gst, capture)
    if held:
        use_system_clock(gst, pipeline)
    restarts = CaptureRestarts()
    threading.Thread(target=timeline.run, daemon=True).start()
    if os.environ.get("VIDEO_BITRATE", "").isdigit():
        encoder.set_bitrate(int(os.environ["VIDEO_BITRATE"]))
    if control_path:
        threading.Thread(target=control, args=(control_path, encoder), daemon=True).start()

    if gst.gst_element_set_state(pipeline, GST_STATE_PLAYING) == GST_STATE_CHANGE_FAILURE:
        say("the pipeline does not start")
        return 1
    bus = gst.gst_element_get_bus(pipeline)
    while True:
        message = gst.gst_bus_timed_pop_filtered(bus, POLL_NS, GST_MESSAGE_ERROR)
        if message:
            reason, debug = ctypes.POINTER(GError)(), ctypes.c_char_p()
            gst.gst_message_parse_error(message, ctypes.byref(reason), ctypes.byref(debug))
            what = f"{reason.contents.message.decode()} ({(debug.value or b'').decode()})"
            if held and message_source(message) == capture:
                say(f"the capture failed: {what}")
                if start_capture_again(gst, pipeline, capture, restarts):
                    continue
            say(f"the pipeline failed: {what}")
            return 1
        if gst.gst_bus_timed_pop_filtered(bus, 0, GST_MESSAGE_EOS):
            say("the pipeline ended")
            return 1


if __name__ == "__main__":
    sys.exit(main())
