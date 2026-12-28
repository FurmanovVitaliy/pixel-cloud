package org.pixelcloud.tv.keys

import org.json.JSONObject
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

// The TV's keys must match common/trust and the browser's WebCrypto byte for byte.
class CryptoTest {
    private fun b(s: String) = Crypto.unb64(s)

    // Made by common/trust, the same as frontend/src/entities/keys/lib/crypto.test.ts takes.
    private val go =
        mapOf(
            "dataKey" to "IiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiI=",
            "deviceMessage" to "cGl4ZWwtY2xvdWQgZGV2aWNlIHYxAHVzZXJfMQBicm93c2VyAFBob25lAHNlc3Npb24tMQAABAIX5hfwtkQ5KCePlpmeaaI6TywVK99tbN9m5bgCgtTtGUp968uXcS0t2jyoWqh2Wlb0X8dYWZZS8ol8ZTBuV5Q=",
            "devicePrivate" to "MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgERERERERERERERERERERERERERERERERERERERERERGhRANCAAQCF+YX8LZEOSgnj5aZnmmiOk8sFSvfbWzfZuW4AoLU7RlKfevLl3EtLdo8qFqodlpW9F/HWFmWUvKJfGUwbleU",
            "devicePublic" to "BAIX5hfwtkQ5KCePlpmeaaI6TywVK99tbN9m5bgCgtTtGUp968uXcS0t2jyoWqh2Wlb0X8dYWZZS8ol8ZTBuV5Q=",
            "identityPublic" to "BAeSkJ5VFZUU7+SFGAQcnPrAG9qAX04ZTHqMKsYOu34vvSkhsYKTe2VECRoPlsFBmHdV29bWcSMRcnaFNc1WX90=",
            "revokeMessage" to "cGl4ZWwtY2xvdWQgcmV2b2tlIHYxAHVzZXJfMQBkZXYtMQAEB5KQnlUVlRTv5IUYBByc+sAb2oBfThlMeowqxg67fi+9KSGxgpN7ZUQJGg+WwUGYd1Xb1tZxIxFydoU1zVZf3Q==",
            "signature" to "xFaxGxpWLaqsNWGHPIXGH4vvjTV2tH46VXKB79SAjTj/eysu1gmfFdEY9x+oIErcC/EdUMuVDfQLplIg1eSPcA==",
            "wrapped" to "BHEHQG/Pty5zBxs0iwF7CQn+twiOnf1WgEec9ul9mXQgk3AYtEF9v+mcvQ/fDuG3Uay5mxp+sPjSB2C5VgxUndjXpjqOxXGfAE1WZvLO0pQcjTtHu2GtziSb9AdEWYtcgtNiF4UApRTZgELHU199zfflbQdT319bVMpBxzo=",
        )

    // Made by the browser's own code (frontend/src/entities/keys/lib/crypto.ts under Node's WebCrypto).
    private val web =
        mapOf(
            "loginValue" to "4991bdec0770348e2cfbb476733834d72c87c85cdccd69f3cb00b4bb61546163",
            "devicePublic" to "BMsJ0nHSkiKZAA29NRiIVWTE04TgDFIzzL/Gg2zbzY+iN/PoQkKdN31oFrCFkV40yIEpAVQyXqvOwe9NZdTggY4=",
            "sealedByPassword" to "LF2zdj1fBpi+FH2OcWG45WFw6K7hsWUMBy08Y7vU+Wu3OBdQKVem5qq9JMcixIMhRdAu/QARWEmq7FxU75RWyyhIb2q5WHX6qC/U7xoF8It3GlsWIf4kArvQvVz4N/tg9hMuUu/hd3URdKCjnOsKLGutMvJ8DTvibYwZWUPfmDAMynHPez35nZr/Drvbr2rwCfu9m86dfkM0S0g2VFAkydR9P4hJ3qGsqzKwwBtlMICNddjEOIE=",
            "dataKey" to "ROItWcFnvHLgu0rUA764udJP/ryefEfLUD9d2EmfuFc=",
            "wrapped" to "BK9+SVxddSG+i5ZbHCoLl6IVwl5yT1bbWL6wx3zTa1NwTzeGEegZaiwHzUJdFKPtwgJ6yjemy3dSFYCw/Os+aJwI9bfTjGGMG85NLnoE2nrB5S2bpKFe8Av7+zDdGmSaSOgCxeD1F2F6UQQy8YKpdQontjN5RsZqufdOkdg=",
        )
    private val webPassword = "пароль-Ünï 🔑"

    @Test fun opensADataKeyGoWrapped() {
        val priv = Crypto.importPrivate(b(go["devicePrivate"]!!))
        assertArrayEquals(b(go["dataKey"]!!), Crypto.unwrapDataKey(priv, b(go["devicePublic"]!!), b(go["wrapped"]!!), "user_1"))
        assertTrue(runCatching { Crypto.unwrapDataKey(priv, b(go["devicePublic"]!!), b(go["wrapped"]!!), "user_2") }.isFailure)
    }

    @Test fun buildsTheMessagesGoSigns() {
        assertArrayEquals(
            b(go["deviceMessage"]!!),
            Crypto.deviceMessage("user_1", "browser", "Phone", "session-1", b(go["devicePublic"]!!), ""),
        )
        assertArrayEquals(b(go["revokeMessage"]!!), Crypto.revokeMessage("user_1", "dev-1", b(go["identityPublic"]!!)))
    }

    @Test fun checksAnIdentitySignatureGoMade() {
        val msg = b(go["deviceMessage"]!!)
        assertTrue(Crypto.verify(b(go["identityPublic"]!!), msg, b(go["signature"]!!)))
        assertFalse(Crypto.verify(b(go["identityPublic"]!!), msg.copyOfRange(1, msg.size), b(go["signature"]!!)))
    }

    @Test fun logsInWithTheBrowsersValue() {
        val salt = "pixel-cloud login v1\u0000${" Alice@Example.com".trim().lowercase()}".toByteArray()
        assertEquals(web["loginValue"], Crypto.pbkdf2(webPassword, salt).joinToString("") { "%02x".format(it) })
    }

    @Test fun opensAKeyTheBrowserSealedWithThePassword() {
        val priv = Crypto.openWithPassword(webPassword, b(web["sealedByPassword"]!!), "user_1")
        assertArrayEquals(b(web["dataKey"]!!), Crypto.unwrapDataKey(priv, b(web["devicePublic"]!!), b(web["wrapped"]!!), "user_1"))
    }

    @Test fun signsWhatItVerifiesAndWrapsTheIdentity() {
        val identity = Crypto.newKeyPair()
        val device = Crypto.newKeyPair()
        val opened =
            Crypto.unwrapIdentity(
                device.private,
                device.public,
                Crypto.wrapIdentity(device.public, identity.private, "user_1"),
                "user_1",
            )
        val msg = Crypto.deviceMessage("user_1", "browser", "TV", "", device.public, "")
        assertTrue(Crypto.verify(identity.public, msg, Crypto.sign(opened, msg)))
    }

    // The hub takes a wrapped identity of up to 512 bytes (hub.proto — AddPlayerDeviceRequest).
    @Test fun keepsTheKeysAsSmallAsTheBrowsers() {
        val k = Crypto.newKeyPair()
        assertTrue(Crypto.exportPrivate(k.private).size < 160)
        assertTrue(Crypto.wrapIdentity(Crypto.newKeyPair().public, k.private, "user_1").size <= 512)
    }

    // Writes what the TV makes for the browser's code to check (KOTLIN_VECTORS=<file>):
    // node checks it with frontend/src/keys/crypto.ts.
    @Test fun printsVectorsForTheBrowser() {
        val out = System.getenv("KOTLIN_VECTORS") ?: return
        val identity = Crypto.newKeyPair()
        val device = Crypto.newKeyPair()
        val dataKey = Crypto.newDataKey()
        val msg = Crypto.deviceMessage("user_1", "browser", "PixelCloud TV app", "s-1", device.public, "")
        File(out).writeText(
            JSONObject()
                .put("identityPublic", Crypto.b64(identity.public))
                .put("devicePublic", Crypto.b64(device.public))
                .put("devicePrivate", Crypto.b64(Crypto.exportPrivate(device.private)))
                .put("message", Crypto.b64(msg))
                .put("signature", Crypto.b64(Crypto.sign(identity.private, msg)))
                .put("dataKey", Crypto.b64(dataKey))
                .put("wrapped", Crypto.b64(Crypto.wrapDataKey(device.public, dataKey, "user_1")))
                .put("wrappedIdentity", Crypto.b64(Crypto.wrapIdentity(device.public, identity.private, "user_1")))
                .put("sealedByPassword", Crypto.b64(Crypto.sealWithPassword(webPassword, device.private, "user_1")))
                .toString(),
        )
    }
}
