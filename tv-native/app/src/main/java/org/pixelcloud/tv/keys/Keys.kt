package org.pixelcloud.tv.keys

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Log
import org.bouncycastle.crypto.params.ECPrivateKeyParameters
import org.json.JSONArray
import org.json.JSONObject
import org.pixelcloud.tv.Api
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

// The player's keys on the TV: keys/manager.ts, sessionKeys.ts and useKeys.ts,
// only what the TV needs — open the keys with the login password, keep a device key of the TV's own,
// give the station the session's keys. The rest (revoking devices, the recovery file, a password
// reset) stays on the site.

class KeysChangedError : Exception(
    "The keys of your account changed in a way this browser cannot check. Do not play until the owner looks into it.",
)

data class Device(val id: String, val kind: String, val name: String, val publicKey: String, val raw: JSONObject) {
    val sessionId get() = raw.optString("sessionId")
    val credentialId get() = raw.optString("credentialId")
}

// KeyState is what the TV makes of the hub's answer: the identity key once its chain checks out and
// the devices it signed.
class KeyState(val keys: JSONObject, val account: String, val player: String, val identity: String?, val devices: List<Device>)

class Unlocked(val player: String, val device: Device, val devicePrivate: ECPrivateKeyParameters, val identityPrivate: ECPrivateKeyParameters)

// LocalKeys is what the TV keeps: the pinned identity key by account, and its own device key —
// sealed under an AES key of the Android Keystore that never leaves it (Android 11 has no ECDH in
// the Keystore, so the device key itself cannot live there).
class LocalKeys(ctx: Context) {
    private val prefs = ctx.getSharedPreferences("keys", Context.MODE_PRIVATE)
    private val alias = "pixelcloud-device-seal"

    // Set only when a device record is stored and its seal will not open. No record leaves this null.
    @Volatile var sealError: Exception? = null

    fun pinned(account: String): Pair<String, String>? {
        val o = prefs.getString("pin.$account", null)?.let { JSONObject(it) } ?: return null
        return o.getString("player") to o.getString("identity")
    }

    fun pin(
        account: String,
        player: String,
        identity: String,
    ) = prefs.edit().putString("pin.$account", JSONObject().put("player", player).put("identity", identity).toString()).apply()

    private fun sealKey(): SecretKey {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (ks.getKey(alias, null) as? SecretKey)?.let { return it }
        val g = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        g.init(
            KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build(),
        )
        return g.generateKey()
    }

    fun device(player: String): Pair<String, ECPrivateKeyParameters>? {
        val raw = prefs.getString("device.$player", null) ?: return null
        return try {
            val o = JSONObject(raw)
            val c = Cipher.getInstance("AES/GCM/NoPadding")
            c.init(Cipher.DECRYPT_MODE, sealKey(), GCMParameterSpec(128, Crypto.unb64(o.getString("iv"))))
            sealError = null
            o.getString("id") to Crypto.importPrivate(c.doFinal(Crypto.unb64(o.getString("sealed"))))
        } catch (e: Exception) {
            sealError = e
            Log.w("PCKEYS", "the TV's own key does not open", e)
            null
        }
    }

    fun saveDevice(
        player: String,
        id: String,
        priv: ECPrivateKeyParameters,
    ) {
        val c = Cipher.getInstance("AES/GCM/NoPadding")
        c.init(Cipher.ENCRYPT_MODE, sealKey())
        val sealed = c.doFinal(Crypto.exportPrivate(priv))
        prefs.edit().putString(
            "device.$player",
            JSONObject().put("id", id).put("iv", Crypto.b64(c.iv))
                .put("sealed", Crypto.b64(sealed)).toString(),
        ).apply()
    }

    // archive memory (sessionKeys.ts — ArchiveMemory): the version the last game from here was sealed as.
    fun seen(player: String) = prefs.getLong("archive.$player", 0)

    fun see(
        player: String,
        version: Long,
    ) = prefs.edit().putLong("archive.$player", version).apply()

    fun forget() = prefs.edit().clear().apply()
}

object Keys {
    const val DEVICE_NAME = "PixelCloud TV app"
    private const val PASSWORD_DEVICE = "Your password"
    private val openedCheck = "pixel-cloud identity check".toByteArray()

    lateinit var local: LocalKeys

    @Volatile var unlocked: Unlocked? = null

    @Volatile var account = ""

    fun init(ctx: Context) {
        if (!::local.isInitialized) local = LocalKeys(ctx.applicationContext)
    }

    // forget drops the opened keys on logout, as useKeys.ts — forgetKeys: another player may log in here.
    // The TV's own device key stays, as the site's browser key does.
    fun forget() {
        unlocked = null
        account = ""
    }

    private fun b(s: String) = Crypto.unb64(s)

    // checkChain: each identity key hands over to the next by a signed revocation; the pinned one is on it.
    private fun checkChain(
        keys: JSONObject,
        pinned: String?,
    ): String? {
        val chain = keys.optJSONArray("identityChain") ?: JSONArray()
        if (chain.length() == 0) {
            if (keys.optString("identityKey").isNotEmpty() || (keys.optJSONArray("devices")?.length() ?: 0) > 0 || pinned != null) {
                throw KeysChangedError()
            }
            return null
        }
        val first = chain.getJSONObject(0)
        if (first.optString("signature").isNotEmpty() || first.optString("revokedDevice").isNotEmpty()) throw KeysChangedError()
        val player = keys.getString("player")
        for (i in 1 until chain.length()) {
            val link = chain.getJSONObject(i)
            val msg = Crypto.revokeMessage(player, link.optString("revokedDevice"), b(link.getString("identityKey")))
            val sig = link.optString("signature")
            if (sig.isEmpty() || !Crypto.verify(b(chain.getJSONObject(i - 1).getString("identityKey")), msg, b(sig))) throw KeysChangedError()
        }
        val current = chain.getJSONObject(chain.length() - 1).getString("identityKey")
        if (current != keys.optString("identityKey")) throw KeysChangedError()
        if (pinned != null && (0 until chain.length()).none { chain.getJSONObject(it).getString("identityKey") == pinned }) throw KeysChangedError()
        return current
    }

    fun load(): KeyState {
        val keys = Api.request("/play/keys")
        val player = keys.getString("player")
        val pinned = local.pinned(account)
        if (pinned != null && pinned.first != player) throw KeysChangedError()
        val identity = checkChain(keys, pinned?.second)
        val devices = ArrayList<Device>()
        if (identity != null) {
            val arr = keys.optJSONArray("devices") ?: JSONArray()
            for (i in 0 until arr.length()) {
                val o = arr.getJSONObject(i)
                val d = Device(o.getString("id"), o.getString("kind"), o.optString("name"), o.getString("publicKey"), o)
                val msg = Crypto.deviceMessage(player, d.kind, d.name, d.sessionId, b(d.publicKey), d.credentialId)
                if (Crypto.verify(b(identity), msg, b(o.optString("endorsement")))) devices += d
            }
            local.pin(account, player, identity)
        }
        return KeyState(keys, account, player, identity, devices)
    }

    private fun open(
        state: KeyState,
        device: Device,
        priv: ECPrivateKeyParameters,
    ): Unlocked {
        val identityPrivate = Crypto.unwrapIdentity(priv, b(device.publicKey), b(device.raw.getString("wrappedIdentity")), state.player)
        val id = state.identity ?: throw KeysChangedError()
        if (!Crypto.verify(b(id), openedCheck, Crypto.sign(identityPrivate, openedCheck))) throw KeysChangedError()
        return Unlocked(state.player, device, priv, identityPrivate)
    }

    private fun unlockHere(state: KeyState): Unlocked? {
        val (id, priv) = local.device(state.player) ?: return null
        val device = state.devices.find { it.id == id } ?: return null
        return runCatching { open(state, device, priv) }.getOrNull()
    }

    private fun unlockWithPassword(
        state: KeyState,
        password: String,
    ): Unlocked? {
        val device = state.devices.find { it.kind == "password" } ?: return null
        val sealed = device.raw.optString("sealedPrivate").ifEmpty { return null }
        return runCatching { open(state, device, Crypto.openWithPassword(password, b(sealed), state.player)) }.getOrNull()
    }

    private fun addDevice(body: JSONObject): JSONObject = Api.request("/play/keys/devices", body)

    private fun newDevice(
        player: String,
        name: String,
        kind: String,
        identity: ECPrivateKeyParameters,
        session: String,
    ): Pair<JSONObject, Crypto.KeyPair> {
        val pair = Crypto.newKeyPair()
        val req =
            JSONObject()
                .put("name", name).put("kind", kind).put("publicKey", Crypto.b64(pair.public))
                .put("endorsement", Crypto.b64(Crypto.sign(identity, Crypto.deviceMessage(player, kind, name, session, pair.public, ""))))
                .put("wrappedIdentity", Crypto.b64(Crypto.wrapIdentity(pair.public, identity, player)))
        if (session.isNotEmpty()) req.put("sessionId", session)
        return req to pair
    }

    private fun passwordDevice(
        player: String,
        identity: ECPrivateKeyParameters,
        password: String,
    ): JSONObject {
        val (req, pair) = newDevice(player, PASSWORD_DEVICE, "password", identity, "")
        return req.put("sealedPrivate", Crypto.b64(Crypto.sealWithPassword(password, pair.private, player)))
    }

    // withWraps gives a new device the data keys this one opens: the sealed copy's, the running
    // session's next upload's and the Steam sign-in's (manager.ts — withCopyWrap).
    private fun withWraps(
        state: KeyState,
        u: Unlocked,
        req: JSONObject,
    ): JSONObject {
        val pub = b(req.getString("publicKey"))
        val mine = { o: JSONObject? -> o?.optJSONObject("wraps")?.optString(u.device.id)?.ifEmpty { null } }
        val archive = state.keys.optJSONObject("archive")
        if (archive?.optBoolean("sealed") == true) {
            val w = mine(archive) ?: throw IllegalStateException("This device cannot open your saved data, so it cannot add another.")
            val key = Crypto.unwrapDataKey(u.devicePrivate, b(u.device.publicKey), b(w), state.player)
            req.put("copyVersion", archive.optString("copyVersion")).put("wrap", Crypto.b64(Crypto.wrapDataKey(pub, key, state.player)))
        }
        state.keys.optJSONObject("pending")?.let { p ->
            mine(p)?.let { w ->
                val _ =
                    runCatching {
                        val key = Crypto.unwrapDataKey(u.devicePrivate, b(u.device.publicKey), b(w), state.player)
                        req.put(
                            "pendingVersion",
                            p.optString("archiveVersion"),
                        ).put("pendingWrap", Crypto.b64(Crypto.wrapDataKey(pub, key, state.player)))
                    }
            }
        }
        state.keys.optJSONObject("steamSignIn")?.let { s ->
            mine(s)?.let { w ->
                val _ =
                    runCatching {
                        val key = Crypto.unwrapSignInKey(u.devicePrivate, b(u.device.publicKey), b(w), state.player)
                        req.put(
                            "steamSignInVersion",
                            s.optString("version"),
                        ).put("steamSignInWrap", Crypto.b64(Crypto.wrapSignInKey(pub, key, state.player)))
                    }
            }
        }
        return req
    }

    // acceptRemote keeps a device key the phone already added for this TV. An empty
    // device id is a sign-in without saves: the session stands, and atLaunch opens nothing.
    fun acceptRemote(
        email: String,
        deviceId: String,
        privateKey: ECPrivateKeyParameters,
    ) {
        account = email
        if (deviceId.isEmpty()) return
        val state = load()
        local.saveDevice(state.player, deviceId, privateKey)
        unlocked = unlockHere(state)
    }

    // atLogin is useKeys.ts — withPassword: open the keys with the password just logged in with (or
    // make them, the first time), and keep a key of the TV's own so the next launch needs no password.
    fun atLogin(
        email: String,
        password: String,
        session: String,
    ) {
        account = email
        var state = load()
        if (state.identity == null) {
            val identity = Crypto.newKeyPair()
            val identityKey = Crypto.b64(identity.public)
            addDevice(passwordDevice(state.player, identity.private, password).put("identityKey", identityKey))
            val (req, pair) = newDevice(state.player, DEVICE_NAME, "browser", identity.private, session)
            val added = addDevice(req)
            local.saveDevice(state.player, added.getString("id"), pair.private)
            local.pin(account, state.player, identityKey)
            unlocked = unlockHere(load())
            return
        }
        val here = unlockHere(state)
        // The password's PBKDF2 (~5 s on the TV) only when this TV's own key does not open them.
        // The site also runs it to notice a password reset elsewhere (replacePassword); the TV has no
        // such step and dropped the result.
        var u = here ?: unlockWithPassword(state, password) ?: return
        if (here == null) {
            val (req, pair) = newDevice(state.player, DEVICE_NAME, "browser", u.identityPrivate, session)
            val added = addDevice(withWraps(state, u, req))
            local.saveDevice(state.player, added.getString("id"), pair.private)
            state = load()
            u = unlockHere(state) ?: u
        }
        if (state.devices.none { it.kind == "password" }) {
            addDevice(
                withWraps(state, u, passwordDevice(state.player, u.identityPrivate, password)),
            )
        }
        unlocked = u
    }

    // atLaunch opens the TV's own key, as useKeys.ts — refresh: no password asked.
    // Call it off the UI thread. True means stay logged in: the key opened, there is nothing to open,
    // or the hub could not be asked. False means a device seal is stored and still will not open,
    // after a few tries — the caller logs the player out. A missing seal is the password sheet, not a logout.
    fun atLaunch(email: String): Boolean =
        synchronized(this) {
            if (unlocked != null && account.equals(email, ignoreCase = true)) return true
            account = email
            unlocked = null
            var lastSeal: Exception? = null
            repeat(4) { n ->
                val state =
                    try {
                        load()
                    } catch (e: Exception) {
                        Log.w("PCKEYS", "keys", e)
                        if (n == 3) return true
                        pause()
                        return@repeat
                    }
                if (state.identity == null) {
                    unlocked = null
                    return true
                }
                local.sealError = null
                unlocked = unlockHere(state)
                if (unlocked != null) return true
                val seal = local.sealError
                if (seal == null) return true
                lastSeal = seal
                if (n < 3) pause()
            }
            Log.w("PCKEYS", "device key stayed sealed", lastSeal)
            unlocked = null
            return false
        }

    private fun pause() {
        try {
            Thread.sleep(350)
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
        }
    }

    private const val LAST_COPY_WAIT_MS = 60_000L
    private const val LAST_COPY_EVERY_MS = 3_000L

    // sessionKeys is sessionKeys.ts: the old copy's data key opened with this device, a new one for the
    // session wrapped for every signed device; a copy older than the last game from here is refused on
    // the TV (the site asks; the TV has no such question yet).
    fun sessionKeys(trusted: Boolean): Pair<JSONObject, () -> Unit> {
        val u = unlocked ?: throw IllegalStateException("Your saved games are not open on this device.")
        var state = load()
        val seen = local.seen(state.player)

        fun offeredOf(s: KeyState) =
            s.keys.optJSONObject("archive")?.takeIf {
                it.optBoolean("sealed")
            }?.optString("archiveVersion")?.toLongOrNull() ?: 0
        // The last game's copy may be on its way to the server — it has just ended: wait for it.
        val until = System.currentTimeMillis() + LAST_COPY_WAIT_MS
        while (offeredOf(state) < seen && System.currentTimeMillis() < until) {
            Thread.sleep(LAST_COPY_EVERY_MS)
            state = load()
        }
        val archive = state.keys.optJSONObject("archive")
        val offered = offeredOf(state)
        if (offered < seen) {
            throw IllegalStateException(
                "The server offers an older copy than your last game on this device made. Your last game may not have been saved, or the owner restored an older copy. If you play with it, newer progress does not come back.",
            )
        }
        var oldKey = ""
        if (offered > 0) {
            val mine =
                archive?.optJSONObject("wraps")?.optString(u.device.id)?.ifEmpty { null }
                    ?: throw IllegalStateException("This device cannot open your saved games.")
            oldKey = Crypto.b64(Crypto.unwrapDataKey(u.devicePrivate, b(u.device.publicKey), b(mine), state.player))
        }
        val next = maxOf(seen, offered) + 1
        val dataKey = Crypto.newDataKey()
        val wraps = JSONObject()
        for (d in state.devices) wraps.put(d.id, Crypto.b64(Crypto.wrapDataKey(b(d.publicKey), dataKey, state.player)))
        Api.request("/play/keys/next", JSONObject().put("archiveVersion", next.toString()).put("wraps", wraps))
        val msg =
            JSONObject().put("old_key", oldKey).put("old_version", offered).put("new_key", Crypto.b64(dataKey))
                .put("new_version", next).put("trusted", trusted)
        if (trusted) openSignIn(state, u)?.takeIf { it.toString().length <= 56 * 1024 }?.let { msg.put("steam_sign_in", it) }
        return msg to { local.see(state.player, next) }
    }

    private fun openSignIn(
        state: KeyState,
        u: Unlocked,
    ): JSONObject? =
        runCatching {
            val s = state.keys.optJSONObject("steamSignIn") ?: return null
            val mine = s.optJSONObject("wraps")?.optString(u.device.id)?.ifEmpty { null } ?: return null
            val key = Crypto.unwrapSignInKey(u.devicePrivate, b(u.device.publicKey), b(mine), state.player)
            JSONObject(String(Crypto.openSignIn(key, b(s.getString("sealed")), state.player, s.getString("version"))))
        }.getOrNull()

    // keepSignIn seals a sign-in a trusted station's Steam renewed, for the devices the identity key signed.
    fun keepSignIn(files: JSONObject) {
        val state = load()
        val version =
            maxOf(
                (state.keys.optJSONObject("steamSignIn")?.optString("version")?.toLongOrNull() ?: 0) + 1,
                System.currentTimeMillis(),
            ).toString()
        val key = Crypto.newDataKey()
        val sealed = Crypto.sealSignIn(key, files.toString().toByteArray(), state.player, version)
        val wraps = JSONObject()
        for (d in state.devices) wraps.put(d.id, Crypto.b64(Crypto.wrapSignInKey(b(d.publicKey), key, state.player)))
        Api.request("/play/keys/steam-sign-in", JSONObject().put("version", version).put("sealed", Crypto.b64(sealed)).put("wraps", wraps))
    }
}
