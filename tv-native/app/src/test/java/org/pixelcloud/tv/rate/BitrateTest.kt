package org.pixelcloud.tv.rate

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

// frontend/src/features/play/rate/bitrate.test.ts, case for case, with its numbers. readSample's cases are not
// here: the TV reads libwebrtc's stats in Regulator.kt, not the browser's report.
class BitrateTest {
    // A second of a stream that comes as asked for, through a path of the given round trip.
    private fun second(
        kbps: Int = 8000,
        lostNow: Int = 0,
        receivedNow: Int = 800,
        decodedNow: Int? = null,
        jitterMs: Double? = 30.0,
        decodeMs: Double? = 5.0,
        rttMs: Double? = 40.0,
    ) = StreamSample(kbps, lostNow, receivedNow, decodedNow, jitterMs, decodeMs, rttMs)

    private fun run(
        start: BitrateState,
        seconds: Int,
        queueMs: Double = 0.0,
        sample: (BitrateState) -> StreamSample = {
            second(kbps = it.target)
        },
    ): BitrateState {
        var state = start
        repeat(seconds) { state = nextBitrate(state, sample(state), queueMs) }
        return state
    }

    private val lan get() = startBitrate(ConnectionPath.LAN)
    private val direct get() = startBitrate(ConnectionPath.DIRECT)

    @Test fun startsAtTheStationsStart() {
        assertEquals(10_000, lan.target)
        assertEquals(25_000, lan.most)
        assertTrue(lan.lan)
        assertEquals(6000, direct.target)
        assertEquals(25_000, direct.most)
        val relay = startBitrate(ConnectionPath.RELAY)
        assertEquals(6000, relay.target)
        assertEquals(18_000, relay.most)
    }

    @Test fun startsNoHigherThanAskedLately() {
        assertEquals(2000, startBitrate(ConnectionPath.DIRECT, 2100).target)
        assertEquals(6000, startBitrate(ConnectionPath.DIRECT, 9000).target)
        assertEquals(8000, startBitrate(ConnectionPath.LAN, 8000).target)
        assertEquals(BITRATE.least, startBitrate(ConnectionPath.RELAY, 300).target)
    }

    @Test fun goesNoHigherWhileNoneIsDecoded() {
        val before = run(lan, 3)
        val after = run(before, 30, 0.0) { second(kbps = it.target, decodedNow = 0, decodeMs = null) }
        assertEquals(before.target, after.target)
    }

    @Test fun cutsByTheLossWhileNoneIsDecoded() {
        var state = direct.copy(target = 3000, over = 1.1, lastKbps = 5269)
        for ((kbps, lost, received) in listOf(Triple(2881, 57, 272), Triple(2128, 40, 199), Triple(336, 40, 37), Triple(189, 72, 17))) {
            state = nextBitrate(state, second(kbps = kbps, lostNow = lost, receivedNow = received, decodedNow = 0, decodeMs = null))
        }
        assertEquals(BITRATE.least, state.target)
    }

    @Test fun keepsTheRoomAFallStartedAt() {
        var state = direct.copy(target = 11_500)
        state = nextBitrate(state, second(kbps = 11_500))
        val fall = second(kbps = 1900, lostNow = 250, receivedNow = 180)
        state = nextBitrate(nextBitrate(state, fall), fall)
        assertEquals(1250, state.target)
        assertEquals(11_500.0, state.estimate!!, 0.0)
        assertNull(state.cautious)
        state = run(state, 28)
        assertEquals(10_750, state.target)
    }

    @Test fun smallStepsAfterAnotherFall() {
        var state = direct.copy(target = 10_000)
        state = nextBitrate(state, second(kbps = 10_000), 150.0)
        assertEquals(7000, state.target)
        state = run(state, 6)
        assertEquals(9500, state.target)
        state = nextBitrate(state, second(kbps = 9500), 150.0)
        assertEquals(6500, state.target)
        assertEquals(BITRATE.cautiousSeconds, state.cautious)
        state = run(state, 2 + 8)
        assertEquals(7500, state.target)
        state = run(state, BITRATE.cautiousSeconds)
        assertEquals(0, state.cautious)
    }

    @Test fun upQuicklyToTheStationsMost() {
        assertEquals(7000, run(direct, 2).target)
        assertEquals(BITRATE.most, run(direct, 60).target)
    }

    @Test fun cutsAtTheFirstSecondOfAQueue() {
        var state = direct.copy(target = 12_000, over = 1.1)
        state = nextBitrate(state, second(kbps = 13_200), 20.0)
        assertEquals(12_000, state.target)
        state = nextBitrate(state, second(kbps = 13_200), 35.0)
        assertEquals(10_750, state.target)
        assertEquals(13_200.0, state.estimate!!, 0.0)
        assertEquals(2, state.rest)
        assertEquals(8000, nextBitrate(direct.copy(target = 10_000), second(kbps = 10_000), 70.0).target)
    }

    @Test fun drainsADeepQueueOrHeavyLossHarder() {
        val state = direct.copy(target = 10_000)
        assertEquals(7000, nextBitrate(state, second(kbps = 10_000), 120.0).target)
        assertEquals(7000, nextBitrate(state, second(kbps = 10_000, lostNow = 60, receivedNow = 800), 0.0).target)
    }

    @Test fun leavesLossWithoutAQueueToFec() {
        val state = direct.copy(target = 10_000)
        assertEquals(10_000, nextBitrate(state, second(kbps = 10_000, lostNow = 30, receivedNow = 900), 5.0).target)
        assertEquals(9000, nextBitrate(state, second(kbps = 10_000, lostNow = 30, receivedNow = 900), 20.0).target)
    }

    @Test fun waitsAfterACutThenBackUnderTheRoomThenSmallSteps() {
        var state = direct.copy(target = 10_000)
        state = nextBitrate(state, second(kbps = 10_000), 40.0)
        assertEquals(9000, state.target)
        state = run(state, 2, 40.0)
        assertEquals(9000, state.target)
        state = run(state, 2)
        assertEquals(9500, state.target)
        state = run(state, 3)
        assertEquals(9500, state.target)
        state = run(state, 1)
        assertEquals(10_000, state.target)
    }

    @Test fun triesTheSameRoomLessOften() {
        var state = direct.copy(target = 10_000)
        val waits = ArrayList<Int?>()
        repeat(6) {
            state = nextBitrate(state.copy(rest = 0, sinceCut = BITRATE.fallSeconds, target = 10_000), second(kbps = 10_000), 40.0)
            waits += state.nearWait
        }
        assertEquals(listOf(4, 8, 16, 32, 60, 60), waits)
        state = nextBitrate(state.copy(rest = 0, sinceCut = BITRATE.fallSeconds, target = 14_000), second(kbps = 14_000), 40.0)
        assertEquals(4, state.nearWait)
    }

    @Test fun doesNotWaitLongerAtItsLeast() {
        var state = direct.copy(target = BITRATE.least)
        repeat(5) { state = nextBitrate(state.copy(rest = 0), second(kbps = 1100), 40.0) }
        assertEquals(BITRATE.nearSeconds, state.nearWait)
        assertTrue(run(state, 2 + BITRATE.nearSeconds) { second(kbps = 1100) }.target > BITRATE.least)
    }

    @Test fun forgetsTheRoomOnceCalmWellOverIt() {
        var state = direct.copy(target = 9500, estimate = 9000.0, nearWait = 32)
        state = run(state, 32) { second(kbps = 9800) }
        assertEquals(9000.0, state.estimate!!, 0.0)
        state = run(state.copy(calm = 0), 32) { second(kbps = 10_500) }
        assertNull(state.estimate)
        val at = state.target
        assertTrue(run(state, 2).target > at * 1.1)
    }

    @Test fun fallsBackToTheRoundTrip() {
        var state = direct.copy(target = 12_000, leastRtt = 29.0)
        state = nextBitrate(state, second(kbps = 13_000, rttMs = 157.0))
        assertEquals(12_000, state.target)
        state = nextBitrate(state, second(kbps = 13_000, rttMs = 265.0))
        assertTrue(state.target < 12_000)
        assertEquals(10_000, nextBitrate(lan.copy(leastRtt = 5.0), second(kbps = 10_000, rttMs = 300.0)).target)
    }

    @Test fun aQueueWhileUsingLittleIsAnothers() {
        val next = nextBitrate(direct.copy(target = 7000), second(kbps = 1700), 64.0)
        assertEquals(7000, next.target)
        assertNull(next.estimate)
    }

    @Test fun cutsFromWhatCameWhenAPathFalls() {
        var state = direct.copy(target = 16_750, over = 1.04)
        state = nextBitrate(state, second(kbps = 4200), 822.0)
        assertEquals(2250, state.target)
        state = nextBitrate(state, second(kbps = 1500, lostNow = 400, receivedNow = 200))
        assertEquals(2250, state.target)
        state = nextBitrate(state, second(kbps = 1500, lostNow = 400, receivedNow = 200))
        assertEquals(1000, state.target)
    }

    @Test fun oneSecondOfAGapIsNotTheRoom() {
        var state = direct.copy(target = 9000)
        state = nextBitrate(state, second(kbps = 9000), 5.0)
        state = nextBitrate(state, second(kbps = 350, lostNow = 35, receivedNow = 100))
        assertEquals(6250, state.target)
    }

    @Test fun theSecondAloneUnderADeepQueue() {
        var state = direct.copy(target = 19_000, most = 25_000)
        state = nextBitrate(state, second(kbps = 19_000), 5.0)
        state = nextBitrate(state, second(kbps = 12_000, lostNow = 300, receivedNow = 900), 400.0)
        val fell = state.target
        state = nextBitrate(state, second(kbps = 3000, lostNow = 200, receivedNow = 300), 600.0)
        assertTrue(state.target < fell * BITRATE.fallShare)
        assertTrue(state.target <= 3000)
    }

    @Test fun drainsTheFirstBufferbloatFall() {
        var state = direct.copy(target = 11_750, over = 1.1)
        state = nextBitrate(state, second(kbps = 12_177), 25.0)
        state = nextBitrate(state, second(kbps = 8070), 30.0)
        state = nextBitrate(state, second(kbps = 4596), 643.0)
        assertEquals(2750, state.target)
    }

    @Test fun cutsTheSecondBufferbloatFallOnce() {
        var state = direct.copy(target = 10_000, over = 1.1, lastKbps = 8134)
        state = nextBitrate(state, second(kbps = 5323), 300.0)
        assertEquals(3250, state.target)
        state = nextBitrate(state, second(kbps = 5612), 789.0)
        assertEquals(3250, state.target)
    }

    @Test fun theFirstBufferbloatFallHoldsToo() {
        var state = direct.copy(target = 11_750, over = 1.1)
        state = nextBitrate(state, second(kbps = 12_177), 25.0)
        state = nextBitrate(state, second(kbps = 8070), 30.0)
        state = nextBitrate(state, second(kbps = 4596), 643.0)
        state = nextBitrate(state, second(kbps = 5596), 1062.0)
        assertEquals(2750, state.target)
    }

    @Test fun deepCutWithinItsBounds() {
        for (queue in listOf(100.0, 150.0, 600.0, 1400.0, 3000.0)) {
            val state = nextBitrate(direct.copy(target = 10_000, lastKbps = 10_000), second(kbps = 10_000), queue)
            assertTrue(state.target <= 10_000 * BITRATE.deepDown)
            assertTrue(state.target >= 10_000 * BITRATE.drainLeast - BITRATE.step)
        }
    }

    @Test fun drainsAQueueOf1400ms() {
        assertEquals(1750, nextBitrate(direct.copy(target = 10_000, lastKbps = 10_000), second(kbps = 6000), 1400.0).target)
    }

    @Test fun cutsAQueueUnderDeepAsMidDown() {
        assertEquals(
            (10_000 * BITRATE.midDown).toInt(),
            nextBitrate(direct.copy(target = 10_000, lastKbps = 10_000), second(kbps = 10_000), 80.0).target,
        )
    }

    @Test fun cutsBetweenTheSeconds() {
        val state = nextBitrate(direct.copy(target = 9000), second(kbps = 9000), 5.0)
        assertNull(atQueue(state, 20.0))
        val cut = atQueue(state, 40.0)!!
        assertEquals(8000, cut.target)
        assertEquals(9000.0, cut.estimate!!, 0.0)
        assertEquals(2, cut.rest)
        assertEquals(6250, atQueue(state, 150.0)?.target)
        assertNull(atQueue(state.copy(rest = 1), 40.0))
        assertNull(atQueue(state.copy(lastKbps = 2000), 40.0))
    }

    @Test fun aQueueAfterAStopIsTheBurst() {
        var state = direct.copy(target = 5250)
        state = nextBitrate(state, second(kbps = 0, jitterMs = null))
        assertNull(atQueue(state, 150.0))
        assertEquals(5250, nextBitrate(state, second(kbps = 1354), 150.0).target)
        assertTrue(nextBitrate(state, second(kbps = 4000, lostNow = 100, receivedNow = 400), 150.0).target < 5250)
    }

    @Test fun waitsForTheFirstFrames() {
        val s = nextBitrate(direct, second(jitterMs = null))
        assertEquals(6000, s.target)
        assertEquals(0, s.calm)
        assertEquals(0, s.rest)
    }

    @Test fun goesUnderTheStationsLeast() {
        assertEquals(BITRATE.least, run(direct, 30, 150.0).target)
    }

    @Test fun isAMessageOfTheInputChannel() {
        val plain = JSONObject(bitrateMessage(7000))
        assertEquals("bitrate", plain.getString("type"))
        assertEquals(7000, plain.getInt("kbps"))
        assertTrue(!plain.has("fps"))
        assertEquals("full", JSONObject(bitrateMessage(3000, "full")).getString("fps"))
        assertEquals("low", JSONObject(bitrateMessage(12000, "low")).getString("fps"))
    }
}
