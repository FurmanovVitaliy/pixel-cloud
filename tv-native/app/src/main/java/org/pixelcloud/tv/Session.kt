package org.pixelcloud.tv

import android.content.Context
import android.content.Intent
import org.pixelcloud.tv.keys.Keys
import kotlin.concurrent.thread

// Session is the app's login as a whole, as auth/useMe.ts — useLogout.
object Session {
    // logOut ends the login on the server, forgets it here and opens the login screen; a failed call to
    // the server still logs out here. Called from any thread.
    fun logOut(ctx: Context) =
        thread {
            val _ = runCatching { Api.logout() }
            Api.clearCookies()
            Api.loginSession = null
            Keys.forget()
            ctx.startActivity(
                Intent(ctx, LoginActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK),
            )
        }
}
