package org.pixelcloud.tv.ui

import android.app.Activity
import android.widget.Button
import org.pixelcloud.tv.Updater
import kotlin.concurrent.thread

// The app's own update: the site names the newest version, the button downloads the
// APK, checks the owner's signature and hands it to Android's installer. Shared by the library's
// nav and the account's version line (Updater).
object UpdateButton {
    // check asks the site for a newer version; when there is one, onNewer gets its name.
    fun check(
        activity: Activity,
        onNewer: (String) -> Unit,
    ) = thread {
        val version = Updater.newer() ?: return@thread
        activity.runOnUiThread {
            if (activity.isFinishing) return@runOnUiThread
            onNewer(version)
        }
    }

    // install wires a button to download the newer APK, check the owner's signature and hand it to
    // Android's installer; a failure says so on the button.
    fun install(
        activity: Activity,
        btn: Button,
    ) {
        val label = btn.text
        btn.setOnClickListener {
            btn.isEnabled = false
            btn.text = "Downloading…"
            thread {
                val err = runCatching { Updater.install(activity) }.exceptionOrNull()
                activity.runOnUiThread {
                    // Android's confirmation is up and Updater does not hear how it ends: the button comes
                    // back, so a cancelled install can be started again.
                    btn.text = if (err != null) "Update failed: ${err.message}" else label
                    btn.isEnabled = true
                }
            }
        }
    }
}
