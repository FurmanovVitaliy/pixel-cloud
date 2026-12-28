package org.pixelcloud.tv.keys

import org.bouncycastle.asn1.pkcs.PrivateKeyInfo
import org.bouncycastle.asn1.sec.SECNamedCurves
import org.bouncycastle.asn1.sec.SECObjectIdentifiers
import org.bouncycastle.crypto.agreement.ECDHBasicAgreement
import org.bouncycastle.crypto.digests.SHA256Digest
import org.bouncycastle.crypto.engines.AESEngine
import org.bouncycastle.crypto.generators.ECKeyPairGenerator
import org.bouncycastle.crypto.generators.HKDFBytesGenerator
import org.bouncycastle.crypto.generators.PKCS5S2ParametersGenerator
import org.bouncycastle.crypto.modes.GCMBlockCipher
import org.bouncycastle.crypto.params.AEADParameters
import org.bouncycastle.crypto.params.ECDomainParameters
import org.bouncycastle.crypto.params.ECKeyGenerationParameters
import org.bouncycastle.crypto.params.ECNamedDomainParameters
import org.bouncycastle.crypto.params.ECPrivateKeyParameters
import org.bouncycastle.crypto.params.ECPublicKeyParameters
import org.bouncycastle.crypto.params.Ed25519PublicKeyParameters
import org.bouncycastle.crypto.params.HKDFParameters
import org.bouncycastle.crypto.params.KeyParameter
import org.bouncycastle.crypto.signers.ECDSASigner
import org.bouncycastle.crypto.signers.Ed25519Signer
import org.bouncycastle.crypto.signers.HMacDSAKCalculator
import org.bouncycastle.crypto.util.PrivateKeyFactory
import org.bouncycastle.crypto.util.PrivateKeyInfoFactory
import java.math.BigInteger
import java.security.SecureRandom
import java.util.Base64

// frontend/src/entities/keys/lib/crypto.ts and steamSignIn.ts on the TV: the same bytes as the
// browser and common/trust — playerdata.go, so the hub checks what the TV signs and the station opens
// what it seals. WebCrypto's forms are kept: raw uncompressed P-256 public keys, PKCS#8 private keys,
// ECDSA signatures as r | s of 32 bytes each.
object Crypto {
    private val random = SecureRandom()
    private val curve = SECNamedCurves.getByName("secp256r1")

    // Named, not explicit: PKCS#8 then names the curve by its OID, as WebCrypto and Go write it (~138
    // bytes; with the curve spelled out it was 591, and the hub refused the wrap of 684 > 512).
    private val domain: ECDomainParameters = ECNamedDomainParameters(SECObjectIdentifiers.secp256r1, curve)

    const val DATA_KEY_SIZE = 32
    private const val PUBLIC_KEY_SIZE = 65
    private const val NONCE_SIZE = 12
    private const val PASSWORD_ITERATIONS = 600_000
    private const val SALT_SIZE = 16

    fun b64(bytes: ByteArray): String = Base64.getEncoder().encodeToString(bytes)

    fun unb64(text: String): ByteArray = Base64.getDecoder().decode(text)

    private fun text(s: String) = s.toByteArray(Charsets.UTF_8)

    private val zero = byteArrayOf(0)

    private fun concat(vararg parts: ByteArray): ByteArray {
        val out = ByteArray(parts.sumOf { it.size })
        var at = 0
        for (p in parts) {
            p.copyInto(out, at)
            at += p.size
        }
        return out
    }

    fun randomBytes(n: Int) = ByteArray(n).also { random.nextBytes(it) }

    // A P-256 key pair: ECDH for a device, ECDSA for the identity — the same curve and form.
    class KeyPair(val private: ECPrivateKeyParameters) {
        val public: ByteArray = domain.g.multiply(private.d).normalize().getEncoded(false)
    }

    fun newKeyPair(): KeyPair {
        val gen = ECKeyPairGenerator()
        gen.init(ECKeyGenerationParameters(domain, random))
        return KeyPair(gen.generateKeyPair().private as ECPrivateKeyParameters)
    }

    private fun publicKey(raw: ByteArray) = ECPublicKeyParameters(curve.curve.decodePoint(raw), domain)

    fun exportPrivate(k: ECPrivateKeyParameters): ByteArray = PrivateKeyInfoFactory.createPrivateKeyInfo(k).encoded

    fun importPrivate(pkcs8: ByteArray): ECPrivateKeyParameters {
        val p = PrivateKeyFactory.createKey(PrivateKeyInfo.getInstance(pkcs8)) as ECPrivateKeyParameters
        return ECPrivateKeyParameters(p.d, domain)
    }

    private fun ecdh(
        private: ECPrivateKeyParameters,
        public: ByteArray,
    ): ByteArray {
        val a = ECDHBasicAgreement().apply { init(private) }
        return a.calculateAgreement(publicKey(public)).toByteArray().let { fixed(it, 32) }
    }

    private fun fixed(
        v: ByteArray,
        size: Int,
    ): ByteArray =
        when {
            v.size == size -> v
            v.size > size -> v.copyOfRange(v.size - size, v.size)
            else -> ByteArray(size - v.size) + v
        }

    private fun hkdf(
        secret: ByteArray,
        salt: ByteArray,
        info: ByteArray,
    ): ByteArray {
        val g = HKDFBytesGenerator(SHA256Digest())
        // WebCrypto's HKDF with an empty salt is a salt of zeros, as RFC 5869 says; BouncyCastle's null is the same.
        g.init(HKDFParameters(secret, if (salt.isEmpty()) null else salt, info))
        return ByteArray(32).also { g.generateBytes(it, 0, 32) }
    }

    private fun gcm(
        encrypt: Boolean,
        key: ByteArray,
        nonce: ByteArray,
        aad: ByteArray,
        input: ByteArray,
    ): ByteArray {
        val c = GCMBlockCipher.newInstance(AESEngine.newInstance())
        c.init(encrypt, AEADParameters(KeyParameter(key), 128, nonce, aad))
        val out = ByteArray(c.getOutputSize(input.size))
        val n = c.processBytes(input, 0, input.size, out, 0)
        val total = n + c.doFinal(out, n)
        return out.copyOf(total)
    }

    private fun dataKeyInfo(player: String) = concat(text("pixel-cloud data key v1"), zero, text(player))

    private fun identityInfo(player: String) = concat(text("pixel-cloud identity v1"), zero, text(player))

    private fun signInKeyInfo(player: String) = concat(text("pixel-cloud steam sign-in key v1"), zero, text(player))

    private fun sealInfo(player: String) = concat(text("pixel-cloud device seal v1"), zero, text(player))

    // wrapFor: a one-time ECDH key, HKDF-SHA256 (salt: both public keys), AES-256-GCM with info as
    // associated data. Out: one-time public key | nonce | sealed secret (trust.WrapDataKey).
    private fun wrapFor(
        devicePublic: ByteArray,
        secret: ByteArray,
        info: ByteArray,
    ): ByteArray {
        val oneTime = newKeyPair()
        val key = hkdf(ecdh(oneTime.private, devicePublic), concat(oneTime.public, devicePublic), info)
        val nonce = randomBytes(NONCE_SIZE)
        return concat(oneTime.public, nonce, gcm(true, key, nonce, info, secret))
    }

    private fun unwrapWith(
        devicePrivate: ECPrivateKeyParameters,
        devicePublic: ByteArray,
        wrapped: ByteArray,
        info: ByteArray,
    ): ByteArray {
        require(wrapped.size >= PUBLIC_KEY_SIZE + NONCE_SIZE + 16) { "the wrapped key is cut off" }
        val oneTimePublic = wrapped.copyOfRange(0, PUBLIC_KEY_SIZE)
        val key = hkdf(ecdh(devicePrivate, oneTimePublic), concat(oneTimePublic, devicePublic), info)
        val nonce = wrapped.copyOfRange(PUBLIC_KEY_SIZE, PUBLIC_KEY_SIZE + NONCE_SIZE)
        return gcm(false, key, nonce, info, wrapped.copyOfRange(PUBLIC_KEY_SIZE + NONCE_SIZE, wrapped.size))
    }

    fun newDataKey() = randomBytes(DATA_KEY_SIZE)

    fun wrapDataKey(
        devicePublic: ByteArray,
        dataKey: ByteArray,
        player: String,
    ) = wrapFor(devicePublic, dataKey, dataKeyInfo(player))

    fun unwrapDataKey(
        priv: ECPrivateKeyParameters,
        pub: ByteArray,
        wrapped: ByteArray,
        player: String,
    ) = unwrapWith(priv, pub, wrapped, dataKeyInfo(player))

    fun wrapSignInKey(
        devicePublic: ByteArray,
        key: ByteArray,
        player: String,
    ) = wrapFor(devicePublic, key, signInKeyInfo(player))

    fun unwrapSignInKey(
        priv: ECPrivateKeyParameters,
        pub: ByteArray,
        wrapped: ByteArray,
        player: String,
    ) = unwrapWith(priv, pub, wrapped, signInKeyInfo(player))

    fun wrapIdentity(
        devicePublic: ByteArray,
        identity: ECPrivateKeyParameters,
        player: String,
    ) = wrapFor(devicePublic, exportPrivate(identity), identityInfo(player))

    fun unwrapIdentity(
        priv: ECPrivateKeyParameters,
        pub: ByteArray,
        wrapped: ByteArray,
        player: String,
    ) = importPrivate(unwrapWith(priv, pub, wrapped, identityInfo(player)))

    fun deviceMessage(
        player: String,
        kind: String,
        name: String,
        session: String,
        publicKey: ByteArray,
        credentialId: String,
    ) = concat(
        text("pixel-cloud device v1"), zero, text(player), zero, text(kind), zero, text(name), zero, text(session), zero,
        text(credentialId), zero, publicKey,
    )

    fun revokeMessage(
        player: String,
        deviceId: String,
        newIdentity: ByteArray,
    ) = concat(text("pixel-cloud revoke v1"), zero, text(player), zero, text(deviceId), zero, newIdentity)

    fun sha256(b: ByteArray): ByteArray {
        val d = SHA256Digest()
        d.update(b, 0, b.size)
        return ByteArray(32).also { d.doFinal(it, 0) }
    }

    // sign: ECDSA P-256 over SHA-256, r | s. Deterministic k (RFC 6979); the verifier cannot tell.
    fun sign(
        identity: ECPrivateKeyParameters,
        message: ByteArray,
    ): ByteArray {
        val s = ECDSASigner(HMacDSAKCalculator(SHA256Digest()))
        s.init(true, identity)
        val (r, ss) = s.generateSignature(sha256(message))
        return fixed(r.toByteArray(), 32) + fixed(ss.toByteArray(), 32)
    }

    fun verify(
        identityPublic: ByteArray,
        message: ByteArray,
        signature: ByteArray,
    ): Boolean =
        try {
            if (signature.size != 64) {
                false
            } else {
                val v = ECDSASigner()
                v.init(false, publicKey(identityPublic))
                v.verifySignature(
                    sha256(message),
                    BigInteger(1, signature.copyOfRange(0, 32)),
                    BigInteger(1, signature.copyOfRange(32, 64)),
                )
            }
        } catch (e: Exception) {
            false
        }

    fun verifyEd25519(
        publicKey: ByteArray,
        message: ByteArray,
        signature: ByteArray,
    ): Boolean =
        try {
            val v = Ed25519Signer()
            v.init(false, Ed25519PublicKeyParameters(publicKey, 0))
            v.update(message, 0, message.size)
            v.verifySignature(signature)
        } catch (e: Exception) {
            false
        }

    // A device key sealed by a secret: HKDF-SHA256 (no salt), AES-256-GCM. Out: nonce | sealed PKCS#8.
    fun sealPrivateKey(
        secret: ByteArray,
        priv: ECPrivateKeyParameters,
        player: String,
    ): ByteArray {
        val info = sealInfo(player)
        val nonce = randomBytes(NONCE_SIZE)
        return concat(nonce, gcm(true, hkdf(secret, ByteArray(0), info), nonce, info, exportPrivate(priv)))
    }

    fun openPrivateKey(
        secret: ByteArray,
        sealed: ByteArray,
        player: String,
    ): ECPrivateKeyParameters {
        val info = sealInfo(player)
        val plain =
            gcm(
                false,
                hkdf(secret, ByteArray(0), info),
                sealed.copyOfRange(0, NONCE_SIZE),
                info,
                sealed.copyOfRange(NONCE_SIZE, sealed.size),
            )
        return importPrivate(plain)
    }

    // pbkdf2 is PBKDF2-SHA256 of the password's UTF-8, as WebCrypto takes it.
    fun pbkdf2(
        password: String,
        salt: ByteArray,
        iterations: Int = PASSWORD_ITERATIONS,
    ): ByteArray {
        val g = PKCS5S2ParametersGenerator(SHA256Digest())
        g.init(text(password), salt, iterations)
        return (g.generateDerivedParameters(256) as KeyParameter).key
    }

    fun sealWithPassword(
        password: String,
        priv: ECPrivateKeyParameters,
        player: String,
    ): ByteArray {
        val salt = randomBytes(SALT_SIZE)
        return concat(salt, sealPrivateKey(pbkdf2(password, salt), priv, player))
    }

    fun openWithPassword(
        password: String,
        sealed: ByteArray,
        player: String,
    ): ECPrivateKeyParameters {
        val salt = sealed.copyOfRange(0, SALT_SIZE)
        return openPrivateKey(pbkdf2(password, salt), sealed.copyOfRange(SALT_SIZE, sealed.size), player)
    }

    // The Steam sign-in (steamSignIn.ts): AES-256-GCM under its own key, the version sealed in.
    private fun signInData(
        player: String,
        version: String,
    ) = text("pixel-cloud steam sign-in v1\n$player\n$version")

    fun openSignIn(
        key: ByteArray,
        sealed: ByteArray,
        player: String,
        version: String,
    ): ByteArray =
        gcm(false, key, sealed.copyOfRange(0, NONCE_SIZE), signInData(player, version), sealed.copyOfRange(NONCE_SIZE, sealed.size))

    fun sealSignIn(
        key: ByteArray,
        body: ByteArray,
        player: String,
        version: String,
    ): ByteArray {
        val nonce = randomBytes(NONCE_SIZE)
        return concat(nonce, gcm(true, key, nonce, signInData(player, version), body))
    }
}
