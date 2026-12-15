package org.pixelcloud.tv.keys

import org.json.JSONObject

// play/stationTrust.ts on the TV: the owner's StationCert of the station, the DTLS
// fingerprint of the offer against the one the owner signed, and the station's signature of a nonce
// over both ends of this connection.
sealed class TrustResult {
    data class Ok(val station: String, val trusted: Boolean) : TrustResult()

    data class Failed(val reason: String) : TrustResult()
}

object StationTrust {
    fun sdpFingerprint(sdp: String): String {
        for (line in sdp.split(Regex("\r?\n"))) {
            val m = Regex("^a=fingerprint:(\\S+) (\\S+)$").find(line.trim()) ?: continue
            return "${m.groupValues[1].lowercase()} ${m.groupValues[2].uppercase()}"
        }
        return ""
    }

    fun handshakeMessage(
        nonce: String,
        station: String,
        player: String,
    ) = "pixel-cloud station handshake v1\n$nonce\n$station\n$player".toByteArray()

    // check runs the whole check; ask sends the nonce on the identity channel and gives the signature.
    fun check(
        ownerKey: String,
        stationCert: String,
        offerSdp: String,
        answerSdp: String,
        ask: (String) -> String,
    ): TrustResult =
        try {
            when {
                ownerKey.isEmpty() -> TrustResult.Failed("this site was built without the owner’s key")
                stationCert.isEmpty() -> TrustResult.Failed("the server has no certificate from the owner")
                else -> {
                    val doc = JSONObject(stationCert)
                    val body = Crypto.unb64(doc.getString("body"))
                    if (!Crypto.verifyEd25519(Crypto.unb64(ownerKey), body, Crypto.unb64(doc.getString("signature")))) {
                        TrustResult.Failed("the station certificate is not signed by the owner")
                    } else {
                        val cert = JSONObject(String(body))
                        val stationFp = sdpFingerprint(offerSdp)
                        if (cert.optString("fingerprint") != stationFp) {
                            TrustResult.Failed("the connection does not come from the server the owner certified")
                        } else {
                            val nonce = Crypto.b64(Crypto.randomBytes(32))
                            val sig = ask(nonce)
                            val msg = handshakeMessage(nonce, stationFp, sdpFingerprint(answerSdp))
                            if (!Crypto.verifyEd25519(Crypto.unb64(cert.getString("identity")), msg, Crypto.unb64(sig))) {
                                TrustResult.Failed("the server could not prove who it is")
                            } else {
                                TrustResult.Ok(cert.optString("name"), cert.optBoolean("trusted", false))
                            }
                        }
                    }
                }
            }
        } catch (e: Exception) {
            TrustResult.Failed(e.message ?: e.toString())
        }
}
