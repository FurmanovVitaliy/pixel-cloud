package org.pixelcloud.tv

import org.bouncycastle.crypto.params.Ed25519PrivateKeyParameters
import org.bouncycastle.crypto.signers.Ed25519Signer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.pixelcloud.tv.keys.Crypto
import java.security.SecureRandom

// The update is installed only with the owner's signature over the file, as common/trust signs it.
class UpdaterTest {
    private val owner = Ed25519PrivateKeyParameters(SecureRandom())
    private val ownerKey = Crypto.b64(owner.generatePublicKey().encoded)

    private fun sig(data: ByteArray): String {
        val digest = Crypto.sha256(data).joinToString("") { "%02x".format(it) }
        val m = "pixel-cloud file v1 $digest".toByteArray()
        val s =
            Ed25519Signer().apply {
                init(true, owner)
                update(m, 0, m.size)
            }
        return Crypto.b64(s.generateSignature()) + "\n"
    }

    @Test fun takesTheOwnersSignature() {
        val apk = "apk".toByteArray()
        assertTrue(Updater.verified(apk, sig(apk), ownerKey))
    }

    // Builds made before the history began again went up to 35; one at or under that would never
    // be offered to a TV that has such a build, nor would Android install it over that build.
    @Test fun versionIsAboveTheBuildsBeforeTheHistoryBeganAgain() {
        assertTrue(BuildConfig.VERSION_CODE > 35)
        assertEquals("0.${BuildConfig.VERSION_CODE}", BuildConfig.VERSION_NAME)
    }

    @Test fun refusesAnotherFileAKeylessBuildAndNonsense() {
        val apk = "apk".toByteArray()
        assertFalse(Updater.verified("apk2".toByteArray(), sig(apk), ownerKey))
        assertFalse(Updater.verified(apk, sig(apk), ""))
        assertFalse(Updater.verified(apk, "not base64!", ownerKey))
        val stranger = Crypto.b64(Ed25519PrivateKeyParameters(SecureRandom()).generatePublicKey().encoded)
        assertFalse(Updater.verified(apk, sig(apk), stranger))
    }
}
