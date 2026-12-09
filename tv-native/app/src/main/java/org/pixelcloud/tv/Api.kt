package org.pixelcloud.tv

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.HttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import org.pixelcloud.tv.lib.CurrentPlay
import org.pixelcloud.tv.lib.SITE_HOST
import org.pixelcloud.tv.model.AuthSession
import org.pixelcloud.tv.model.Catalog
import org.pixelcloud.tv.model.GameAccess
import org.pixelcloud.tv.model.PlayerStats
import org.pixelcloud.tv.model.SteamLibrary
import org.pixelcloud.tv.model.User
import org.pixelcloud.tv.model.parseCatalog
import org.pixelcloud.tv.model.parseGameAccess
import org.pixelcloud.tv.model.parseSession
import org.pixelcloud.tv.model.parseStats
import org.pixelcloud.tv.model.parseSteam
import org.pixelcloud.tv.model.parseUser
import java.security.KeyStore
import java.util.concurrent.TimeUnit
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

// The gateway's HTTP API, as the site's frontend uses it.
class ApiError(val status: Int, val serviceCode: String, message: String) : Exception(message)

object Api {
    const val APP_ID = 1
    val USER_AGENT = "PixelCloudTV/${BuildConfig.VERSION_NAME} (Android TV)"
    private val JSON = "application/json".toMediaType()

    lateinit var http: OkHttpClient
        private set
    private lateinit var jar: SavedCookies

    // Login cookies (access_token, refresh_token, session_id) stay between launches, sealed under
    // an AES key of the Android Keystore that never leaves it — the same way the device key is.
    // A line still stored as plain text is read once and rewritten sealed.
    private class SavedCookies(private val prefs: android.content.SharedPreferences) : CookieJar {
        private val cookies = HashMap<String, Cookie>()

        init {
            val url = HttpUrl.Builder().scheme("https").host(host()).build()
            var legacy = false
            for (line in prefs.getStringSet("all", emptySet())!!.toSet()) {
                val plain =
                    if (isSealed(line)) {
                        unseal(line)
                    } else {
                        legacy = true
                        line
                    }
                if (plain != null) Cookie.parse(url, plain)?.let { cookies[it.name] = it }
            }
            if (legacy) write()
        }

        @Synchronized override fun saveFromResponse(
            url: HttpUrl,
            cookies: List<Cookie>,
        ) {
            for (c in cookies) this.cookies[c.name] = c
            write()
        }

        @Synchronized override fun loadForRequest(url: HttpUrl): List<Cookie> {
            val now = System.currentTimeMillis()
            return cookies.values.filter { it.expiresAt > now && it.matches(url) }
        }

        @Synchronized fun clear() {
            cookies.clear()
            prefs.edit().clear().apply()
        }

        private fun write() {
            prefs.edit().putStringSet("all", cookies.values.map { seal(it.toString()) }.toSet()).apply()
        }

        // pixelcloud-cookies: its own alias, not the device key's (keys/Keys.kt — sealKey).
        private fun sealKey(): SecretKey {
            val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
            (ks.getKey(COOKIE_ALIAS, null) as? SecretKey)?.let { return it }
            val g = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
            g.init(
                KeyGenParameterSpec.Builder(COOKIE_ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                    .setKeySize(256)
                    .build(),
            )
            return g.generateKey()
        }

        // A sealed line is the JSON envelope. A plain cookie line is not, so an old jar is told apart
        // without trying to parse ciphertext as a cookie.
        private fun isSealed(line: String) =
            try {
                val o = JSONObject(line)
                o.has("iv") && o.has("sealed")
            } catch (_: Exception) {
                false
            }

        private fun seal(plain: String): String {
            val c = Cipher.getInstance("AES/GCM/NoPadding")
            c.init(Cipher.ENCRYPT_MODE, sealKey())
            return JSONObject()
                .put("iv", java.util.Base64.getEncoder().encodeToString(c.iv))
                .put("sealed", java.util.Base64.getEncoder().encodeToString(c.doFinal(plain.toByteArray(Charsets.UTF_8))))
                .toString()
        }

        private fun unseal(stored: String): String? =
            try {
                val o = JSONObject(stored)
                val c = Cipher.getInstance("AES/GCM/NoPadding")
                c.init(Cipher.DECRYPT_MODE, sealKey(), GCMParameterSpec(128, java.util.Base64.getDecoder().decode(o.getString("iv"))))
                String(c.doFinal(java.util.Base64.getDecoder().decode(o.getString("sealed"))), Charsets.UTF_8)
            } catch (_: Exception) {
                null
            }

        private companion object {
            const val COOKIE_ALIAS = "pixelcloud-cookies"
        }
    }

    fun clearCookies() = jar.clear()

    fun init(ctx: Context) {
        if (::http.isInitialized) return
        loginPrefs = ctx.getSharedPreferences("login", Context.MODE_PRIVATE)
        val jar = SavedCookies(ctx.getSharedPreferences("cookies", Context.MODE_PRIVATE))
        this.jar = jar
        http =
            OkHttpClient.Builder()
                .cookieJar(jar)
                // auth names the login "PixelCloud TV app" by this (services/auth/utils/device.go).
                .addInterceptor { it.proceed(it.request().newBuilder().header("User-Agent", USER_AGENT).build()) }
                .connectTimeout(10, TimeUnit.SECONDS)
                .pingInterval(0, TimeUnit.SECONDS)
                .build()
    }

    // The id of this TV's login session, kept from the login (auth/thisDevice.ts): it marks "this device"
    // in the session list and "here" on the player's game.
    var loginSession: String?
        get() = loginPrefs.getString("session", null)
        set(v) {
            loginPrefs.edit().apply { if (v == null) remove("session") else putString("session", v) }.apply()
        }
    private lateinit var loginPrefs: android.content.SharedPreferences

    private fun host() = SITE_HOST

    private fun send(
        path: String,
        body: JSONObject?,
    ): okhttp3.Response {
        val b = Request.Builder().url(BuildConfig.SITE + path)
        if (body != null) b.post(body.toString().toRequestBody(JSON))
        return http.newCall(b.build()).execute()
    }

    private fun parse(res: okhttp3.Response): JSONObject =
        res.use {
            val text = it.body?.string().orEmpty()
            val data = if (text.isBlank()) JSONObject() else JSONObject(text)
            if (!it.isSuccessful) {
                val fields = data.optJSONObject("fields")?.let { f -> " " + f.toString() } ?: ""
                throw ApiError(
                    it.code,
                    data.optString("service_code"),
                    data.optString("message", "request failed with status ${it.code}") + fields,
                )
            }
            data
        }

    private val noRefresh = setOf("/auth/login", "/auth/refresh-token", "/auth/logout")

    // request repeats a call once after refreshing an expired access token, as client.ts does.
    fun request(
        path: String,
        body: JSONObject? = null,
    ): JSONObject {
        val res = send(path, body)
        if (res.code == 401 && path.substringBefore('?') !in noRefresh && refresh()) {
            res.close()
            return parse(send(path, body))
        }
        return parse(res)
    }

    fun refresh(): Boolean = runCatching { send("/auth/refresh-token", JSONObject()).use { it.isSuccessful } }.getOrDefault(false)

    // loginValue is what is logged in with instead of the password.
    fun loginValue(
        email: String,
        password: String,
    ): String {
        val salt = "pixel-cloud login v1\u0000${email.trim().lowercase()}".toByteArray()
        val bits = org.pixelcloud.tv.keys.Crypto.pbkdf2(password, salt)
        return bits.joinToString("") { "%02x".format(it) }
    }

    // passwordLogin logs in with the value derived from the password, never the password.
    // It gives the login session's id: the TV's own key is tied to it.
    fun passwordLogin(
        email: String,
        password: String,
    ): String {
        return login(email, loginValue(email, password))
    }

    private fun login(
        email: String,
        value: String,
    ): String = request("/auth/login", JSONObject().put("email", email).put("password", value).put("appId", APP_ID)).optString("sessionId")

    // A TV sign-in the phone confirms. The short code is shown and put in the QR;
    // the device code stays here and is what pollTvLogin asks with.
    data class TvCode(val userCode: String, val deviceCode: String)

    data class TvPoll(val status: String, val sessionId: String, val email: String, val deviceId: String)

    fun startTvLogin(publicKey: String): TvCode {
        val o = request("/auth/tv-login", JSONObject().put("appId", APP_ID).put("publicKey", publicKey))
        return TvCode(o.getString("userCode"), o.getString("deviceCode"))
    }

    // Pending until the phone allows it. An approved answer also sets the session cookies,
    // the same way a password login does.
    fun pollTvLogin(deviceCode: String): TvPoll {
        val o = request("/auth/tv-login/poll", JSONObject().put("deviceCode", deviceCode))
        return TvPoll(o.optString("status"), o.optString("sessionId"), o.optString("email"), o.optString("deviceId"))
    }

    // me gives the logged-in account, or null when not logged in.
    fun me(): User? = runCatching { parseUser(request("/auth/me").getJSONObject("user")) }.getOrNull()

    // The library, with the system's mode and, in the steam mode, the player's Steam games (api/games.ts).
    fun catalog(): Catalog = parseCatalog(request("/games"))

    fun game(id: String): GameAccess = parseGameAccess(request("/games/" + java.net.URLEncoder.encode(id, "UTF-8")))

    // Asks Steam again which games the player owns.
    fun refreshSteam(): SteamLibrary = parseSteam(request("/games/steam/refresh", JSONObject()))!!

    // The player's own play session, if any.
    fun currentPlay(): CurrentPlay? {
        val r = request("/play/current")
        val game = r.optString("gameId")
        if (!r.optBoolean("active") || game.isEmpty()) return null
        return CurrentPlay(game, r.optBoolean("connected"), r.optString("loginSessionId"))
    }

    // Ends the player's own session of the game, so another can start at once.
    fun endPlay(gameId: String) {
        request("/play/end", JSONObject().put("gameId", gameId))
    }

    // The player's own play and hosting stats.
    fun stats(): PlayerStats = parseStats(request("/play/stats"))

    fun sessions(): List<AuthSession> {
        val arr = request("/auth/sessions?app_id=$APP_ID").optJSONArray("sessions") ?: JSONArray()
        return (0 until arr.length()).map { parseSession(arr.getJSONObject(it)) }
    }

    fun revokeSession(id: String) {
        request("/auth/revoke-session", JSONObject().put("sessionId", id).put("appId", APP_ID))
    }

    fun revokeAllSessions() {
        request("/auth/revoke-all-sessions", JSONObject().put("appId", APP_ID))
    }

    fun logout() {
        request("/auth/logout", JSONObject())
    }

    fun steamUnlink() {
        request("/auth/steam/unlink", JSONObject())
    }

    fun play(
        gameId: String,
        width: Int,
        height: Int,
        vendor: String,
        product: String,
    ): String {
        val env =
            JSONObject()
                .put("platform", "PLATFORM_WEB")
                .put("displayWidth", width)
                .put("displayHeight", height)
                .put("inputType", "INPUT_GAMEPAD")
                .put("inputVendor", vendor)
                .put("inputProduct", product)
        return request("/play", JSONObject().put("gameId", gameId).put("playerEnv", env)).getString("sessionId")
    }

    // GET /play/ice-servers (play/ice.ts): STUN and the VPS's relay with a password for a day.
    fun iceServers(): List<org.webrtc.PeerConnection.IceServer> {
        val arr = runCatching { request("/play/ice-servers").optJSONArray("iceServers") }.getOrNull() ?: JSONArray()
        val out = ArrayList<org.webrtc.PeerConnection.IceServer>()
        for (i in 0 until arr.length()) {
            val s = arr.getJSONObject(i)
            val urls = s.optJSONArray("urls") ?: continue
            if (urls.length() == 0) continue
            val b = org.webrtc.PeerConnection.IceServer.builder((0 until urls.length()).map { urls.getString(it) })
            if (s.optString("username").isNotEmpty()) b.setUsername(s.getString("username")).setPassword(s.optString("credential"))
            out += b.createIceServer()
        }
        if (out.isEmpty()) out += org.webrtc.PeerConnection.IceServer.builder("stun:stun.l.google.com:19302").createIceServer()
        return out
    }

    fun socketUrl() = BuildConfig.SITE.replace("https://", "wss://") + "/play"
}
