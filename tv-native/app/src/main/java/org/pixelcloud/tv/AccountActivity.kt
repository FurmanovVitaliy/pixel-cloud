package org.pixelcloud.tv

import android.content.Context
import android.graphics.Canvas
import android.graphics.Outline
import android.graphics.Paint
import android.graphics.drawable.GradientDrawable
import android.os.Bundle
import android.text.SpannableString
import android.text.Spanned
import android.text.TextUtils
import android.text.style.ForegroundColorSpan
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.ViewOutlineProvider
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import org.pixelcloud.tv.keys.Keys
import org.pixelcloud.tv.lib.SITE_HOST
import org.pixelcloud.tv.lib.badgeMeta
import org.pixelcloud.tv.lib.emblemOf
import org.pixelcloud.tv.lib.sized
import org.pixelcloud.tv.model.AuthSession
import org.pixelcloud.tv.model.Badge
import org.pixelcloud.tv.model.Catalog
import org.pixelcloud.tv.model.PlayerStats
import org.pixelcloud.tv.model.User
import org.pixelcloud.tv.ui.BadgeEmblem
import org.pixelcloud.tv.ui.ImageLoader
import org.pixelcloud.tv.ui.KeyboardSheet
import org.pixelcloud.tv.ui.Motion
import org.pixelcloud.tv.ui.NavBar
import org.pixelcloud.tv.ui.PixelField
import org.pixelcloud.tv.ui.SiteLook
import org.pixelcloud.tv.ui.TextField
import org.pixelcloud.tv.ui.TvActivity
import org.pixelcloud.tv.ui.UpdateButton
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlin.concurrent.thread

// AccountActivity is AccountPage.tsx: the profile's header stays put, the two columns under it scroll
// (sessions on the left; Steam, play, saves and the app's version on the right).
class AccountActivity : TvActivity() {
    private val L = SiteLook
    private lateinit var nav: NavBar
    private lateinit var header: LinearLayout
    lateinit var sessionsColumn: LinearLayout
    lateinit var restColumn: LinearLayout

    // G2: show every session, not just the first three.
    private var allSessions = false

    // G2: the "Log out everywhere" confirmation, in place.
    private var confirmAll = false

    // G3: the "Unlink" confirmation, in place.
    private var confirmUnlink = false

    // The data the screen loaded, to rebuild a section when its state changes.
    private var lastSessions: List<AuthSession>? = null
    private var sessionsBody: LinearLayout? = null
    private var steamBody: LinearLayout? = null
    private var savesBody: LinearLayout? = null
    private var steamUser: User? = null

    override fun onCreate(b: Bundle?) {
        super.onCreate(b)
        val side = L.px(this, 80f).toInt()
        val frame = FrameLayout(this).apply { setBackgroundColor(L.ground) }
        frame.addView(PixelField(this, 0.5f, 0.25f), FrameLayout.LayoutParams(-1, -1))
        val root = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        nav = NavBar(this, NavBar.Section.ACCOUNT)
        root.addView(nav, LinearLayout.LayoutParams(-1, L.px(this, 72f).toInt()))
        root.addView(
            View(this).apply { setBackgroundColor((L.line and 0x00FFFFFF) or 0x99000000.toInt()) },
            LinearLayout.LayoutParams(-1, maxOf(1, L.px(this, 1f).toInt())),
        )
        header =
            LinearLayout(this).apply {
                gravity = Gravity.CENTER_VERTICAL
                setPadding(0, L.px(this@AccountActivity, 40f).toInt(), 0, L.px(this@AccountActivity, 32f).toInt())
            }
        root.addView(
            header,
            LinearLayout.LayoutParams(-1, -2).apply {
                leftMargin = side
                rightMargin = side
            },
        )
        root.addView(
            View(this).apply { setBackgroundColor(L.line) },
            LinearLayout.LayoutParams(-1, L.dp(this@AccountActivity, 1f).toInt()).apply {
                leftMargin = side
                rightMargin = side
            },
        )
        // lg:grid-cols-2 gap-14: two columns side by side, the whole body scrolls under the header.
        val gap = L.px(this, 56f).toInt()
        sessionsColumn = column()
        restColumn = column()
        val cols =
            LinearLayout(this).apply {
                setPadding(side, L.px(this@AccountActivity, 32f).toInt(), side, L.px(this@AccountActivity, 32f).toInt())
                addView(sessionsColumn, LinearLayout.LayoutParams(0, -2, 1f))
                addView(restColumn, LinearLayout.LayoutParams(0, -2, 1f).apply { leftMargin = gap })
            }
        root.addView(
            ScrollView(this).apply {
                isVerticalScrollBarEnabled = false
                addView(cols)
            },
            LinearLayout.LayoutParams(-1, 0, 1f),
        )
        frame.addView(root, FrameLayout.LayoutParams(-1, -1))
        keyboard = KeyboardSheet(this, frame)
        setContentView(frame)
        load()
    }

    private fun column() = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }

    private fun load() =
        thread {
            // me() is null on any failure; the header then stays empty.
            val user = Api.me()
            if (user != null && !Keys.atLaunch(user.email)) {
                Session.logOut(this)
                return@thread
            }
            // The numbers are extra: without them the header still shows.
            val stats = runCatching { Api.stats() }.getOrNull()
            val sessions = runCatching { Api.sessions() }.getOrNull()
            val catalog = runCatching { Api.catalog() }.getOrNull()
            runOnUiThread {
                if (isFinishing) return@runOnUiThread
                if (user == null) return@runOnUiThread
                nav.setUser(user.username)
                header(user, stats)
                sessionsSection(sessions)
                steamSection(user)
                playSection(stats, catalog)
                savesSection(user)
                versionSection()
            }
        }

    // The header: the avatar or the name's first letter, the name, the e-mail with Admin, the numbers, Log out.
    // focus: Log out takes the ring on the first paint; a rebuild after Unlink leaves it where it is.
    private fun header(
        user: User,
        stats: PlayerStats?,
        focus: Boolean = true,
    ) {
        header.removeAllViews()
        val size = L.px(this, 64f).toInt()
        val avatar =
            FrameLayout(this).apply {
                background =
                    GradientDrawable().apply {
                        shape = GradientDrawable.OVAL
                        setColor(L.raised)
                    }
                outlineProvider =
                    object : ViewOutlineProvider() {
                        override fun getOutline(
                            v: View,
                            o: Outline,
                        ) = o.setOval(0, 0, v.width, v.height)
                    }
                clipToOutline = true
                if (user.avatarUrl.isNotEmpty()) {
                    val img = ImageView(this@AccountActivity).apply { scaleType = ImageView.ScaleType.CENTER_CROP }
                    ImageLoader.load(img, user.avatarUrl, size, size)
                    addView(img, FrameLayout.LayoutParams(-1, -1))
                } else {
                    addView(
                        L.body(this@AccountActivity, user.username.take(1).uppercase(), 26f, L.ink, 700).apply { gravity = Gravity.CENTER },
                        FrameLayout.LayoutParams(-1, -1),
                    )
                }
            }
        header.addView(avatar, LinearLayout.LayoutParams(size, size))
        val gap = L.px(this, 20f).toInt()
        header.addView(
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                addView(
                    L.title(this@AccountActivity, user.username).apply {
                        isSingleLine = true
                        ellipsize = TextUtils.TruncateAt.END
                    },
                )
                addView(
                    LinearLayout(this@AccountActivity).apply {
                        addView(
                            L.body(this@AccountActivity, user.email, 15f, L.muted).apply {
                                isSingleLine = true
                                ellipsize = TextUtils.TruncateAt.END
                            },
                            LinearLayout.LayoutParams(-2, -2),
                        )
                        if (user.role == "ADMIN") {
                            addView(
                                L.body(this@AccountActivity, "Admin", 15f, L.ink, 600),
                                LinearLayout.LayoutParams(-2, -2).apply { leftMargin = L.px(this@AccountActivity, 8f).toInt() },
                            )
                        }
                    },
                )
            },
            LinearLayout.LayoutParams(0, -2, 1f).apply { leftMargin = gap },
        )
        if (stats != null) header.addView(statsStrip(stats), LinearLayout.LayoutParams(-2, -2).apply { leftMargin = gap })
        val out =
            L.button(this, "Log out", SiteLook.Variant.QUIET, R.drawable.ic_log_out).apply {
                setOnClickListener {
                    isEnabled = false
                    Session.logOut(this@AccountActivity)
                }
            }
        header.addView(
            out,
            LinearLayout.LayoutParams(-2, L.buttonHeight(this@AccountActivity, SiteLook.Variant.QUIET)).apply { leftMargin = gap },
        )
        Motion.rise(header)
        if (focus && !NavBar.pinSection) out.requestFocus()
    }

    // PlayerStats.tsx — StatsStrip: the pixels with the coin, the hours played and hosted.
    private fun statsStrip(s: PlayerStats) =
        LinearLayout(this).apply {
            gravity = Gravity.CENTER_VERTICAL
            val coin = L.px(this@AccountActivity, 20f).toInt()
            addView(PixelCoin(this@AccountActivity), LinearLayout.LayoutParams(coin, coin))
            addView(
                L.body(this@AccountActivity, s.points.toString(), 15f, L.ink, 700),
                LinearLayout.LayoutParams(-2, -2).apply { leftMargin = L.px(this@AccountActivity, 8f).toInt() },
            )
            for ((label, ms) in listOf("Played" to s.playedMs, "Hosted" to s.hostedMs)) {
                addView(
                    LinearLayout(this@AccountActivity).apply {
                        gravity = Gravity.CENTER_VERTICAL
                        addView(L.body(this@AccountActivity, label.uppercase(), 12f, L.muted, 600).apply { letterSpacing = 0.08f })
                        addView(
                            L.body(this@AccountActivity, duration(ms), 15f, L.ink, 600),
                            LinearLayout.LayoutParams(-2, -2).apply { leftMargin = L.px(this@AccountActivity, 8f).toInt() },
                        )
                    },
                    LinearLayout.LayoutParams(-2, -2).apply { leftMargin = L.px(this@AccountActivity, 24f).toInt() },
                )
            }
        }

    // A section of the columns: the h2, the muted line, and the content under it. Two sections are
    // gap-8 apart, and the next one draws the line and then pt-8 before its title
    // ([&>section+section]:border-t [&>section+section]:pt-8). The title used to start on the line.
    private fun section(
        col: LinearLayout,
        title: String,
        subtitle: String,
    ): LinearLayout {
        val follows = col.childCount > 0
        if (follows) {
            col.addView(
                View(this).apply { setBackgroundColor(L.line) },
                LinearLayout.LayoutParams(
                    -1,
                    L.dp(this@AccountActivity, 1f).toInt(),
                ).apply { topMargin = L.px(this@AccountActivity, 32f).toInt() },
            )
        }
        val s = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        s.addView(L.h2(this, title))
        if (subtitle.isNotEmpty()) {
            s.addView(
                L.body(this, subtitle, 14f, L.muted),
                LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 4f).toInt() },
            )
        }
        col.addView(
            s,
            LinearLayout.LayoutParams(-1, -2).apply {
                if (follows) topMargin = L.px(this@AccountActivity, 32f).toInt()
            },
        )
        return s
    }

    // G2: where you are logged in.
    private fun sessionsSection(sessions: List<AuthSession>?) {
        lastSessions = sessions
        val col = section(sessionsColumn, "Where you are logged in", "End a session you do not recognise.")
        val body = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        sessionsBody = body
        col.addView(body, LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 20f).toInt() })
        rebuildSessions()
    }

    private fun rebuildSessions() {
        val body = sessionsBody ?: return
        body.removeAllViews()
        val sessions = lastSessions
        if (sessions == null) {
            body.addView(L.alert(this, "The session list did not load."))
            return
        }
        val current = Api.loginSession
        val active =
            sessions.filter { it.status == "SESSION_ACTIVE" }
                .sortedWith(
                    Comparator { a, b ->
                        val c = (a.sessionId != current).compareTo(b.sessionId != current)
                        if (c != 0) c else b.lastActivity.compareTo(a.lastActivity)
                    },
                )
        val listed = if (allSessions) active else active.take(SESSIONS_SHOWN)
        for (s in listed) body.addView(sessionRow(s, s.sessionId == current), LinearLayout.LayoutParams(-1, -2))
        // One line, as AccountPage: "Show more" on the left, the rest on the right (ml-auto).
        // mt-5 matches the gap between two End session buttons. The question's minimum width is
        // cleared so a short column ellipsizes it instead of painting over "Show more". If the
        // question still does not fit whole, "Show more" is what leaves.
        val row =
            LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                isBaselineAligned = false
            }
        val quiet = L.buttonHeight(this, SiteLook.Variant.QUIET)
        val gap = L.px(this, 8f).toInt()
        val show =
            if (active.size > SESSIONS_SHOWN) {
                L.button(
                    this,
                    if (allSessions) "Show fewer" else "Show ${active.size - SESSIONS_SHOWN} more",
                    SiteLook.Variant.QUIET,
                ).apply {
                    setOnClickListener {
                        allSessions = !allSessions
                        rebuildSessions()
                    }
                }
            } else {
                null
            }
        if (show != null) row.addView(show, LinearLayout.LayoutParams(-2, quiet))
        if (active.size > 1 && !confirmAll) {
            val right =
                LinearLayout(this).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL or Gravity.END
                    isBaselineAligned = false
                }
            right.addView(
                dangerButton("Log out everywhere").apply {
                    setOnClickListener {
                        confirmAll = true
                        rebuildSessions()
                    }
                },
                LinearLayout.LayoutParams(-2, quiet),
            )
            row.addView(right, LinearLayout.LayoutParams(0, -2, 1f).apply { if (show != null) leftMargin = gap })
        }
        if (active.size > 1 && confirmAll) {
            val question =
                L.body(this, "End every session, this one too?", 14f, L.ink).apply {
                    minWidth = 0
                    minimumWidth = 0
                    isSingleLine = true
                    ellipsize = TextUtils.TruncateAt.END
                    gravity = Gravity.END or Gravity.CENTER_VERTICAL
                }
            row.addView(
                question,
                LinearLayout.LayoutParams(0, -2, 1f).apply {
                    if (show != null) leftMargin = gap
                    rightMargin = gap
                },
            )
            row.addView(
                dangerButton("Log out everywhere").apply {
                    setOnClickListener {
                        thread {
                            val _ = runCatching { Api.revokeAllSessions() }
                            Session.logOut(this@AccountActivity)
                        }
                    }
                },
                LinearLayout.LayoutParams(-2, quiet),
            )
            val cancel =
                L.button(this, "Cancel", SiteLook.Variant.QUIET).apply {
                    setOnClickListener {
                        confirmAll = false
                        rebuildSessions()
                    }
                }
            row.addView(cancel, LinearLayout.LayoutParams(-2, quiet).apply { leftMargin = gap })
            if (show != null) {
                question.post {
                    val available = question.width - question.compoundPaddingLeft - question.compoundPaddingRight
                    if (question.paint.measureText(question.text.toString()) > available + 0.5f) {
                        (question.layoutParams as LinearLayout.LayoutParams).leftMargin = 0
                        row.removeView(show)
                    }
                }
            }
            cancel.post { cancel.requestFocus() }
        }
        if (row.childCount > 0) {
            body.addView(row, LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 20f).toInt() })
        }
    }

    // Quiet button whose label is danger, as AccountPage's text-danger/85.
    private fun dangerButton(text: String) = L.button(this, text, SiteLook.Variant.QUIET, textTone = SiteLook.danger)

    // A session's line: the device's icon, its name with "This device" when it is this TV, the
    // country and the last active, and End (AccountPage.tsx — SessionRow).
    private fun sessionRow(
        s: AuthSession,
        current: Boolean,
    ): View {
        // Baseline alignment would pin End session to the date line. The site centres it on the row.
        val row =
            LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                isBaselineAligned = false
                setPadding(0, L.px(this@AccountActivity, 16f).toInt(), 0, L.px(this@AccountActivity, 16f).toInt())
            }
        val iconSize = L.px(this, 40f).toInt()
        val icon =
            FrameLayout(this).apply {
                background =
                    GradientDrawable().apply {
                        cornerRadius = L.px(this@AccountActivity, 10f)
                        setColor(if (current) (L.ember and 0x00FFFFFF) or 0x1F000000 else L.raised)
                    }
            }
        val glyph = L.px(this, 18f).toInt()
        val img =
            ImageView(this).apply {
                setImageResource(deviceIcon(s.device))
                scaleType = ImageView.ScaleType.FIT_CENTER
                imageTintList = android.content.res.ColorStateList.valueOf(if (current) L.ember else L.muted)
            }
        icon.addView(img, FrameLayout.LayoutParams(glyph, glyph, Gravity.CENTER))
        row.addView(icon, LinearLayout.LayoutParams(iconSize, iconSize))
        val textCol = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        // The name stays as wide as its text, so "This device" sits beside it. A weight here
        // stretched the name and pushed the mark against End session.
        val nameRow =
            LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                isBaselineAligned = false
            }
        nameRow.addView(
            L.body(this@AccountActivity, s.device.ifEmpty { "Unknown device" }, 15f, L.ink, 600).apply {
                isSingleLine = true
                ellipsize = TextUtils.TruncateAt.END
                maxWidth = L.px(this@AccountActivity, 420f).toInt()
            },
            LinearLayout.LayoutParams(-2, -2).apply { if (current) rightMargin = L.px(this@AccountActivity, 8f).toInt() },
        )
        if (current) {
            nameRow.addView(
                TextView(this).apply {
                    text = "This device".uppercase()
                    setTextColor(L.ember)
                    textSize = L.textPx(this@AccountActivity, 11f)
                    typeface = L.font(this@AccountActivity, 700)
                    letterSpacing = 0.04f
                    gravity = Gravity.CENTER
                    setPadding(L.px(this@AccountActivity, 8f).toInt(), 0, L.px(this@AccountActivity, 8f).toInt(), 0)
                    background =
                        GradientDrawable().apply {
                            cornerRadius = L.px(this@AccountActivity, 999f)
                            setColor((L.ember and 0x00FFFFFF) or 0x1F000000)
                        }
                },
                LinearLayout.LayoutParams(-2, L.px(this@AccountActivity, 20f).toInt()),
            )
        }
        textCol.addView(nameRow)
        val where = if (s.country.isEmpty()) "" else "${s.country} · "
        textCol.addView(
            L.body(this@AccountActivity, "${where}last active ${whenText(s.lastActivity)}", 13f, L.muted).apply {
                isSingleLine = true
                ellipsize = TextUtils.TruncateAt.END
            },
            LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 2f).toInt() },
        )
        row.addView(
            textCol,
            LinearLayout.LayoutParams(0, -2, 1f).apply {
                leftMargin = L.px(this@AccountActivity, 16f).toInt()
                rightMargin = L.px(this@AccountActivity, 16f).toInt()
            },
        )
        row.addView(
            dangerButton("End session").apply {
                setOnClickListener {
                    if (current) {
                        Session.logOut(this@AccountActivity)
                    } else {
                        thread {
                            val _ = runCatching { Api.revokeSession(s.sessionId) }
                            runOnUiThread { rebuildSessions() }
                        }
                    }
                }
            },
            LinearLayout.LayoutParams(-2, L.buttonHeight(this, SiteLook.Variant.QUIET)),
        )
        return row
    }

    // G3: steam.
    private fun steamSection(user: User) {
        steamUser = user
        val col = section(sessionsColumn, "Steam", "Play the Steam games your account owns.")
        val body = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        steamBody = body
        col.addView(body, LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 20f).toInt() })
        rebuildSteam()
    }

    // Cancel puts the ring back on the section's own Unlink.
    private fun steamFocus() {
        val row = steamBody?.getChildAt(0) as? LinearLayout ?: return
        row.getChildAt(row.childCount - 1)?.let { b -> b.post { b.requestFocus() } }
    }

    private fun rebuildSteam() {
        val body = steamBody ?: return
        val user = steamUser ?: return
        body.removeAllViews()
        if (user.steamId.isNotEmpty()) {
            val row =
                LinearLayout(this).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            row.addView(
                L.body(this@AccountActivity, user.steamId, 15f, L.ink, 600).apply {
                    isSingleLine = true
                    ellipsize = TextUtils.TruncateAt.END
                },
                LinearLayout.LayoutParams(0, -2, 1f).apply { rightMargin = L.px(this@AccountActivity, 12f).toInt() },
            )
            if (confirmUnlink) {
                row.addView(
                    L.body(this@AccountActivity, "Unlink?", 14f, L.ink),
                    LinearLayout.LayoutParams(-2, -2).apply { rightMargin = L.px(this@AccountActivity, 8f).toInt() },
                )
                row.addView(
                    L.button(this, "Unlink", SiteLook.Variant.QUIET).apply {
                        setOnClickListener {
                            thread {
                                val _ = runCatching { Api.steamUnlink() }
                                val u = runCatching { Api.me() }.getOrNull()
                                // Off the main thread: there the call threw, runCatching ate it and the
                                // header lost its numbers.
                                val stats = runCatching { Api.stats() }.getOrNull()
                                runOnUiThread {
                                    if (u != null) {
                                        confirmUnlink = false
                                        steamUser = u
                                        header(u, stats, focus = false)
                                        rebuildSteam()
                                        // The section has no button left; the ring goes to the account's tab,
                                        // not to whatever Android picks (it picked Log out).
                                        nav.focusCurrent()
                                    }
                                }
                            }
                        }
                    },
                    LinearLayout.LayoutParams(-2, L.buttonHeight(this@AccountActivity, SiteLook.Variant.QUIET)).apply {
                        leftMargin = L.px(this@AccountActivity, 8f).toInt()
                    },
                )
                val cancel =
                    L.button(this, "Cancel", SiteLook.Variant.QUIET).apply {
                        setOnClickListener {
                            confirmUnlink = false
                            rebuildSteam()
                            steamFocus()
                        }
                    }
                row.addView(
                    cancel,
                    LinearLayout.LayoutParams(-2, L.buttonHeight(this@AccountActivity, SiteLook.Variant.QUIET)).apply {
                        leftMargin = L.px(this@AccountActivity, 8f).toInt()
                    },
                )
                // The pressed Unlink is gone with the rebuild; the ring stays in the question, on Cancel.
                cancel.post { cancel.requestFocus() }
            } else {
                row.addView(
                    L.button(this, "Unlink", SiteLook.Variant.QUIET).apply {
                        setOnClickListener {
                            confirmUnlink = true
                            rebuildSteam()
                        }
                    },
                    LinearLayout.LayoutParams(-2, L.buttonHeight(this, SiteLook.Variant.QUIET)),
                )
            }
            body.addView(row, LinearLayout.LayoutParams(-1, -2))
        } else {
            body.addView(
                L.body(this@AccountActivity, "Link your Steam account on $SITE_HOST.", 15f, L.muted),
                LinearLayout.LayoutParams(-1, -2),
            )
        }
    }

    // G4: your play. Columns are as wide as their text (PlayerStats.tsx): the favourite, with its
    // poster, on the left; last session over the stations on the right, 48px between them.
    private fun playSection(
        stats: PlayerStats?,
        catalog: Catalog?,
    ) {
        val col = section(restColumn, "Your play", if (stats?.sessions == 0L) "Play a game to start counting." else "")
        if (stats == null) return
        if (stats.sessions > 0) {
            val favourite = stats.favoriteGameId.takeIf { it.isNotEmpty() }?.let { id -> catalog?.games?.find { g -> g.id == id } }
            val grid =
                LinearLayout(this).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.TOP
                    isBaselineAligned = false
                }
            if (favourite != null) grid.addView(playRow("Favourite game", favourite.name, favourite.posterUrl))
            val right = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
            val last = stats.last
            if (last != null) {
                val name = catalog?.games?.find { g -> g.id == last.gameId }?.name ?: "A game"
                val date = dateText(last.endedAtMs)
                right.addView(
                    playRow("Last session", playedLine(name, duration(last.playedMs), date)),
                    LinearLayout.LayoutParams(-1, -2),
                )
            }
            val hostedLp = LinearLayout.LayoutParams(-1, -2)
            if (right.childCount > 0) hostedLp.topMargin = L.px(this, 16f).toInt()
            right.addView(
                playRow("Your stations hosted", if (stats.guests == 1L) "1 other player" else "${stats.guests} other players"),
                hostedLp,
            )
            val rightLp = LinearLayout.LayoutParams(0, -2, 1f)
            if (grid.childCount > 0) rightLp.leftMargin = L.px(this, 48f).toInt()
            grid.addView(right, rightLp)
            col.addView(grid, LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 20f).toInt() })
        }
        val badges =
            LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                isBaselineAligned = false
            }
        val gap = L.px(this, 16f).toInt()
        stats.badges.forEachIndexed { i, b ->
            badges.addView(badgeItem(b), LinearLayout.LayoutParams(0, -2, 1f).apply { if (i > 0) leftMargin = gap })
        }
        col.addView(badges, LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 24f).toInt() })
    }

    // "Valheim · 0 min · Dec 2, 2026", the date in the muted colour.
    private fun playedLine(
        name: String,
        played: String,
        date: String,
    ): CharSequence {
        val head = "$name · $played · "
        return SpannableString(head + date).apply {
            setSpan(ForegroundColorSpan(L.muted), head.length, length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
        }
    }

    // A line of the "Your play" section: the muted label over the value, with the poster when it
    // has one (PlayerStats.tsx — Row). A poster keeps the row as wide as its text; without one the
    // value fills the column and ellipsizes.
    private fun playRow(
        label: String,
        value: CharSequence,
        poster: String = "",
    ): View {
        val row = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        row.addView(L.body(this, label.uppercase(), 12f, L.muted, 600).apply { letterSpacing = 0.08f })
        val valueRow =
            LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                isBaselineAligned = false
            }
        if (poster.isNotEmpty()) {
            val img =
                ImageView(this).apply {
                    scaleType = ImageView.ScaleType.CENTER_CROP
                    clipToOutline = true
                    outlineProvider =
                        object : ViewOutlineProvider() {
                            override fun getOutline(
                                v: View,
                                o: Outline,
                            ) = o.setRoundRect(0, 0, v.width, v.height, L.px(this@AccountActivity, 4f))
                        }
                }
            val w = L.px(this, 60f).toInt()
            val h = L.px(this, 80f).toInt()
            ImageLoader.load(img, sized(poster, "cover_big"), w, h)
            valueRow.addView(img, LinearLayout.LayoutParams(w, h).apply { rightMargin = L.px(this@AccountActivity, 12f).toInt() })
        }
        val valueText =
            L.body(this, "", 15f, L.ink, 400).apply {
                text = value
                isSingleLine = true
                ellipsize = TextUtils.TruncateAt.END
            }
        if (poster.isNotEmpty()) {
            valueText.maxWidth = L.px(this, 280f).toInt()
            valueRow.addView(valueText, LinearLayout.LayoutParams(-2, -2))
            row.addView(valueRow, LinearLayout.LayoutParams(-2, -2).apply { topMargin = L.px(this@AccountActivity, 4f).toInt() })
        } else {
            valueRow.addView(valueText, LinearLayout.LayoutParams(0, -2, 1f))
            row.addView(valueRow, LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 4f).toInt() })
        }
        return row
    }

    // A badge: the drawn emblem at the site's fallback size (40 inside a 48 slot), the caption
    // centred under it, the progress as "1 / 10 h", the reward with its coin (PlayerStats.tsx).
    private fun badgeItem(b: Badge): View {
        val meta = badgeMeta(b.id)
        val item =
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                gravity = Gravity.CENTER_HORIZONTAL
            }
        val art = L.px(this, 40f).toInt()
        item.addView(BadgeEmblem(this, emblemOf(b.id), b.earned), LinearLayout.LayoutParams(art, art))

        fun caption(
            text: String,
            color: Int,
            weight: Int = 400,
        ) = L.body(this, text, 12f, color, weight).apply {
            gravity = Gravity.CENTER
            textAlignment = View.TEXT_ALIGNMENT_CENTER
            hyphenationFrequency = android.text.Layout.HYPHENATION_FREQUENCY_NONE
        }
        item.addView(
            caption(meta.name, if (b.earned) L.ink else L.muted),
            LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 12f).toInt() },
        )
        if (!b.earned) {
            val unit = if (meta.unit.isEmpty()) "" else " ${meta.unit}"
            item.addView(
                caption("${b.progress} / ${b.goal}$unit", L.faint),
                LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 2f).toInt() },
            )
        }
        if (b.reward > 0) {
            val reward =
                LinearLayout(this).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                    isBaselineAligned = false
                }
            val coin = L.px(this, 12f).toInt()
            reward.addView(PixelCoin(this, muted = !b.earned), LinearLayout.LayoutParams(coin, coin))
            reward.addView(
                caption("+${b.reward}", if (b.earned) L.ink else L.faint, 600),
                LinearLayout.LayoutParams(-2, -2).apply { leftMargin = L.px(this@AccountActivity, 4f).toInt() },
            )
            item.addView(
                reward,
                LinearLayout.LayoutParams(-2, -2).apply {
                    topMargin = L.px(this@AccountActivity, 2f).toInt()
                    gravity = Gravity.CENTER_HORIZONTAL
                },
            )
        }
        return item
    }

    // G5: saves.
    private fun savesSection(user: User) {
        val col = section(restColumn, "Your saves", "")
        val body = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        savesBody = body
        col.addView(body, LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 20f).toInt() })
        rebuildSaves(user)
    }

    private fun rebuildSaves(user: User) {
        val body = savesBody ?: return
        body.removeAllViews()
        if (org.pixelcloud.tv.keys.Keys.unlocked != null) {
            body.addView(
                L.body(this@AccountActivity, "Your saves are open on this TV.", 15f, L.ink),
                LinearLayout.LayoutParams(-1, -2),
            )
            return
        }
        body.addView(
            L.body(this@AccountActivity, "This TV keeps no key to them yet. Enter your password to open them here.", 14f, L.muted),
            LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 8f).toInt() },
        )
        val password = TextField(this, "Your password", secret = true)
        password.onOpen = { keyboard?.open(it) }
        val error = L.alert(this, "").apply { visibility = View.GONE }
        val open = L.button(this, "Open saves", SiteLook.Variant.PRIMARY)
        password.onSubmit = { open.performClick() }
        open.setOnClickListener {
            if (password.value.isEmpty()) return@setOnClickListener
            open.isEnabled = false
            open.text = "OPENING…"
            val pw = password.value
            thread {
                val r =
                    runCatching {
                        org.pixelcloud.tv.keys.Keys.atLogin(
                            org.pixelcloud.tv.keys.Keys.account,
                            pw,
                            Api.loginSession ?: "",
                        )
                        org.pixelcloud.tv.keys.Keys.unlocked != null
                    }
                runOnUiThread {
                    if (r.getOrNull() == true) {
                        rebuildSaves(user)
                        return@runOnUiThread
                    }
                    open.isEnabled = true
                    open.text = "OPEN SAVES"
                    error.text = r.exceptionOrNull()?.message ?: "The password did not open your saves."
                    error.visibility = View.VISIBLE
                }
            }
        }
        body.addView(password, LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 16f).toInt() })
        body.addView(
            open,
            LinearLayout.LayoutParams(-1, L.buttonHeight(this@AccountActivity, SiteLook.Variant.PRIMARY)).apply {
                topMargin = L.px(this@AccountActivity, 12f).toInt()
            },
        )
        body.addView(error, LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 12f).toInt() })
    }

    // The version and its update share one row: the name on the left, Install update on the right.
    private fun versionSection() {
        val col = section(restColumn, "App", "")
        val row =
            LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                isBaselineAligned = false
            }
        row.addView(
            L.body(this, "PixelCloud TV ${BuildConfig.VERSION_NAME}", 14f, L.muted).apply {
                minWidth = 0
                minimumWidth = 0
            },
            LinearLayout.LayoutParams(0, -2, 1f),
        )
        col.addView(
            row,
            LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@AccountActivity, 4f).toInt() },
        )
        UpdateButton.check(this) { version ->
            val btn = L.button(this, "Install update $version", SiteLook.Variant.OUTLINE)
            UpdateButton.install(this, btn)
            row.addView(
                btn,
                LinearLayout.LayoutParams(-2, L.buttonHeight(this@AccountActivity, SiteLook.Variant.OUTLINE)).apply {
                    leftMargin = L.px(this@AccountActivity, 16f).toInt()
                },
            )
        }
    }

    // The device's icon, as the site's DeviceIcon (AccountPage.tsx).
    private fun deviceIcon(device: String): Int {
        return when {
            Regex("tv app", RegexOption.IGNORE_CASE).containsMatchIn(device) -> R.drawable.ic_tv
            Regex("ipad", RegexOption.IGNORE_CASE).containsMatchIn(device) -> R.drawable.ic_tablet
            Regex("ios|iphone|android", RegexOption.IGNORE_CASE).containsMatchIn(device) -> R.drawable.ic_smartphone
            else -> R.drawable.ic_monitor
        }
    }

    // The last active's time, as the site's when (AccountPage.tsx).
    private fun whenText(iso: String): String {
        return try {
            val d = Instant.parse(iso).atZone(ZoneId.systemDefault())
            DateTimeFormatter.ofPattern("MMM d, yyyy, h:mm a", Locale.ENGLISH).format(d)
        } catch (e: Exception) {
            "—"
        }
    }

    // A date from milliseconds, as the site's toLocaleDateString (PlayerStats.tsx — last session).
    private fun dateText(ms: Long): String {
        return try {
            val d = Instant.ofEpochMilli(ms).atZone(ZoneId.systemDefault())
            DateTimeFormatter.ofPattern("MMM d, yyyy", Locale.ENGLISH).format(d)
        } catch (e: Exception) {
            "—"
        }
    }

    // LB and RB step to the library. The ring stays on the section that opened.
    override fun onResume() {
        super.onResume()
        if (NavBar.pinSection) nav.post { if (NavBar.pinSection) nav.focusCurrent() }
    }

    override fun dispatchKeyEvent(e: KeyEvent): Boolean {
        NavBar.noteKey(e)
        if (keyboard?.isOpen != true && nav.onKey(e)) return true
        return super.dispatchKeyEvent(e)
    }

    companion object {
        // PlayerStats.tsx — duration: whole hours, or minutes under an hour.
        fun duration(ms: Long): String {
            val minutes = ms / 60_000
            return if (minutes < 60) "$minutes min" else "${minutes / 60} h"
        }

        // AccountPage.tsx — SESSIONS_SHOWN.
        private const val SESSIONS_SHOWN = 3
    }
}

// PlayerStats.tsx — PixelCoin: an octagon of ember pixels with a cent sign cut in the ground's colour.
// muted draws the coin in faint, as a reward that is not earned yet.
class PixelCoin(ctx: Context, private val muted: Boolean = false) : View(ctx) {
    private val paint = Paint()

    override fun onDraw(c: Canvas) {
        if (width == 0 || height == 0) return
        val rows = COIN.size
        COIN.forEachIndexed { y, row ->
            val cols = row.length
            row.forEachIndexed { x, cell ->
                if (cell == '.') return@forEachIndexed
                paint.color =
                    when {
                        cell == 'c' -> SiteLook.ground
                        muted -> SiteLook.faint
                        else -> SiteLook.ember
                    }
                c.drawRect(
                    (x * width / cols).toFloat(),
                    (y * height / rows).toFloat(),
                    ((x + 1) * width / cols).toFloat(),
                    ((y + 1) * height / rows).toFloat(),
                    paint,
                )
            }
        }
    }

    private companion object {
        val COIN =
            listOf(
                "....####....",
                "..########..",
                ".#####c####.",
                ".###ccccc##.",
                "###c########",
                "###c########",
                "###c########",
                "###c########",
                ".###ccccc##.",
                ".#####c####.",
                "..########..",
                "....####....",
            )
    }
}
