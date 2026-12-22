package org.pixelcloud.tv.keys

import org.bouncycastle.crypto.params.Ed25519PrivateKeyParameters
import org.bouncycastle.crypto.signers.Ed25519Signer
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.security.SecureRandom

// frontend/src/features/play/session/stationTrust.test.ts, case for case.
class StationTrustTest {
    private val stationPrint = "sha-256 " + "AB:".repeat(31) + "CD"
    private val playerPrint = "sha-256 " + "01:".repeat(31) + "02"
    private val offerSdp = "v=0\r\na=fingerprint:sha-256 ${"ab:".repeat(31)}cd\r\n"
    private val answerSdp = "v=0\r\na=fingerprint:sha-256 ${"01:".repeat(31)}02\r\n"

    private fun key() = Ed25519PrivateKeyParameters(SecureRandom())

    private fun pub(k: Ed25519PrivateKeyParameters) = Crypto.b64(k.generatePublicKey().encoded)

    private fun sign(
        k: Ed25519PrivateKeyParameters,
        data: ByteArray,
    ): String {
        val s =
            Ed25519Signer().apply {
                init(true, k)
                update(data, 0, data.size)
            }
        return Crypto.b64(s.generateSignature())
    }

    // A world of an owner, a station it certified, and a check answered with the given key.
    private inner class World(extra: Map<String, Any> = emptyMap()) {
        val owner = key()
        val station = key()
        val cert: String

        init {
            val body = JSONObject().put("name", "alice-pc").put("identity", pub(station)).put("fingerprint", stationPrint)
            for ((k, v) in extra) body.put(k, v)
            val bytes = body.toString().toByteArray()
            cert = JSONObject().put("body", Crypto.b64(bytes)).put("signature", sign(owner, bytes)).toString()
        }

        fun answeringWith(k: Ed25519PrivateKeyParameters): (String) -> String =
            { nonce ->
                sign(k, StationTrust.handshakeMessage(nonce, stationPrint, playerPrint))
            }

        fun check(
            ownerKey: String = pub(owner),
            stationCert: String = cert,
            offer: String = offerSdp,
            ask: (String) -> String = answeringWith(station),
        ) = StationTrust.check(ownerKey, stationCert, offer, answerSdp, ask)
    }

    @Test fun readsTheFirstFingerprint() {
        assertEquals(stationPrint, StationTrust.sdpFingerprint(offerSdp))
        assertEquals("", StationTrust.sdpFingerprint("v=0\r\n"))
    }

    @Test fun trustsTheCertifiedStationThatSignsTheNonce() {
        assertEquals(TrustResult.Ok("alice-pc", false), World().check())
    }

    @Test fun readsTheOwnersTrustWithTheSteamSignIn() {
        assertEquals(TrustResult.Ok("alice-pc", true), World(mapOf("trusted" to true)).check())
        assertEquals(TrustResult.Ok("alice-pc", false), World(mapOf("trusted" to "yes")).check())
    }

    @Test fun warnsWhenTheCertificateIsNotTheOwners() {
        val w = World()
        assertEquals(TrustResult.Failed("the station certificate is not signed by the owner"), w.check(ownerKey = pub(key())))
    }

    @Test fun warnsWhenTheOfferComesFromAnotherCertificate() {
        val other = "v=0\r\na=fingerprint:sha-256 ${"EE:".repeat(31)}EE\r\n"
        assertTrue(World().check(offer = other) is TrustResult.Failed)
    }

    @Test fun warnsWhenAnotherKeyAnswers() {
        val w = World()
        assertEquals(TrustResult.Failed("the server could not prove who it is"), w.check(ask = w.answeringWith(key())))
    }

    @Test fun warnsWithoutACertificateAnOwnerKeyOrAnAnswer() {
        val w = World()
        assertTrue(w.check(stationCert = "") is TrustResult.Failed)
        assertTrue(w.check(ownerKey = "") is TrustResult.Failed)
        assertEquals(TrustResult.Failed("no answer"), w.check(ask = { throw IllegalStateException("no answer") }))
    }
}
