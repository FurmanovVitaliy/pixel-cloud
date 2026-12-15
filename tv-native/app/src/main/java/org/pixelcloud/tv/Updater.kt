package org.pixelcloud.tv

import android.app.Activity
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.util.Log
import okhttp3.Request
import org.json.JSONObject
import org.pixelcloud.tv.keys.Crypto

// The app's own update: the site names the newest version, the APK comes from /download/
// with the owner's signature (.sig, as the station's: Ed25519 over "pixel-cloud file v1 <sha256 hex>",
// common/trust — FileMessage), checked against the owner's key built in before Android is asked to
// install it. Android then installs it only over an app of the same signing key.
object Updater {
    private const val TAG = "PCUPDATE"
    private val base = BuildConfig.SITE + "/download/pixelcloud-tv"

    // newer gives the newest version's name when it is newer than this one.
    fun newer(): String? =
        runCatching {
            val o = get("$base.json").let { JSONObject(String(it)) }
            if (o.getInt("versionCode") > BuildConfig.VERSION_CODE) o.optString("versionName") else null
        }.onFailure { Log.w(TAG, "check", it) }.getOrNull()

    private fun get(url: String): ByteArray =
        Api.http.newCall(Request.Builder().url(url).build()).execute().use {
            if (!it.isSuccessful) throw IllegalStateException("$url: ${it.code}")
            it.body!!.bytes()
        }

    // verified is common/trust — VerifySignature over the file in memory.
    fun verified(
        apk: ByteArray,
        sigText: String,
        ownerKey: String,
    ): Boolean {
        if (ownerKey.isEmpty()) return false
        val digest = Crypto.sha256(apk).joinToString("") { "%02x".format(it) }
        val sig = runCatching { Crypto.unb64(sigText.trim()) }.getOrNull() ?: return false
        return Crypto.verifyEd25519(Crypto.unb64(ownerKey), "pixel-cloud file v1 $digest".toByteArray(), sig)
    }

    // install downloads, checks and hands the APK to Android's installer; the player confirms there.
    fun install(activity: Activity) {
        val apk = get("$base.apk")
        val sig = String(get("$base.apk.sig"))
        if (!verified(apk, sig, BuildConfig.OWNER_KEY)) throw SecurityException("not signed by the owner")
        val installer = activity.packageManager.packageInstaller
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL)
        val id = installer.createSession(params)
        installer.openSession(id).use { s ->
            s.openWrite("pixelcloud-tv.apk", 0, apk.size.toLong()).use {
                it.write(apk)
                s.fsync(it)
            }
            val intent = Intent(activity, InstallResult::class.java)
            val pending = PendingIntent.getBroadcast(activity, id, intent, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_MUTABLE)
            s.commit(pending.intentSender)
        }
    }
}

// InstallResult shows Android's confirmation of the install, and logs how it ended.
class InstallResult : BroadcastReceiver() {
    override fun onReceive(
        ctx: Context,
        intent: Intent,
    ) {
        when (intent.getIntExtra(PackageInstaller.EXTRA_STATUS, -1)) {
            PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                @Suppress("DEPRECATION")
                val confirm = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT) ?: return
                ctx.startActivity(confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            }
            else -> Log.i("PCUPDATE", "install: ${intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE)}")
        }
    }
}
