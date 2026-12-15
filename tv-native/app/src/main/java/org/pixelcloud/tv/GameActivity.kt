package org.pixelcloud.tv

import android.content.Intent
import android.os.Bundle
import android.os.SystemClock
import android.text.TextUtils
import android.view.Gravity
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import org.pixelcloud.tv.keys.Keys
import org.pixelcloud.tv.lib.CurrentPlay
import org.pixelcloud.tv.lib.GameAction
import org.pixelcloud.tv.lib.absoluteUrl
import org.pixelcloud.tv.lib.ageTag
import org.pixelcloud.tv.lib.canPlay
import org.pixelcloud.tv.lib.gameAction
import org.pixelcloud.tv.lib.gameActionHint
import org.pixelcloud.tv.lib.gameActionText
import org.pixelcloud.tv.lib.playLabel
import org.pixelcloud.tv.lib.playState
import org.pixelcloud.tv.lib.sized
import org.pixelcloud.tv.model.Game
import org.pixelcloud.tv.model.GameAccess
import org.pixelcloud.tv.ui.FadedBanner
import org.pixelcloud.tv.ui.GamepadStatus
import org.pixelcloud.tv.ui.ImageLoader
import org.pixelcloud.tv.ui.Motion
import org.pixelcloud.tv.ui.NavBar
import org.pixelcloud.tv.ui.PixelField
import org.pixelcloud.tv.ui.Screenshots
import org.pixelcloud.tv.ui.ShotGlow
import org.pixelcloud.tv.ui.SiteLook
import org.pixelcloud.tv.ui.StateScreen
import org.pixelcloud.tv.ui.TvActivity
import java.util.Locale
import kotlin.concurrent.thread

// GameActivity is GamePage.tsx: the game loads, or the page says it is gone. The bar is the site's
// header; under it the dot field, the faded banner, and the colour of the shot on screen.
class GameActivity : TvActivity() {
    private lateinit var body: FrameLayout
    private lateinit var nav: NavBar
    private lateinit var id: String
    private var play: CurrentPlay? = null
    private var shots: Screenshots? = null
    private var glow: ShotGlow? = null
    private val bannerProbe by lazy { ImageView(this) }
    private val glowProbe by lazy { ImageView(this) }
    private val triggerDown = BooleanArray(2)
    private var steppedAt = 0L

    // LT/RT step the screenshots wherever the focus is. Many pads report the triggers only as axes,
    // so a key and a rising axis both count, and a press that arrives as both steps once.
    override fun dispatchKeyEvent(e: KeyEvent): Boolean {
        NavBar.noteKey(e)
        if (nav.onKey(e)) return true
        if (e.keyCode == KeyEvent.KEYCODE_BUTTON_L2 || e.keyCode == KeyEvent.KEYCODE_BUTTON_R2) {
            PadMap.note(e.device)
            if (e.action == KeyEvent.ACTION_DOWN && e.repeatCount == 0) {
                stepShots(if (e.keyCode == KeyEvent.KEYCODE_BUTTON_L2) -1 else 1)
            }
            return true
        }
        return super.dispatchKeyEvent(e)
    }

    override fun dispatchGenericMotionEvent(e: MotionEvent): Boolean {
        if (e.action == MotionEvent.ACTION_MOVE && PadMap.isPad(e.device)) {
            val axes =
                floatArrayOf(
                    maxOf(e.getAxisValue(MotionEvent.AXIS_LTRIGGER), e.getAxisValue(MotionEvent.AXIS_BRAKE)),
                    maxOf(e.getAxisValue(MotionEvent.AXIS_RTRIGGER), e.getAxisValue(MotionEvent.AXIS_GAS)),
                )
            for (i in 0..1) {
                if (!triggerDown[i] && axes[i] > 0.55f) {
                    triggerDown[i] = true
                    stepShots(if (i == 0) -1 else 1)
                } else if (triggerDown[i] && axes[i] < 0.35f) {
                    triggerDown[i] = false
                }
            }
        }
        return super.dispatchGenericMotionEvent(e)
    }

    private fun stepShots(d: Int) {
        val now = SystemClock.uptimeMillis()
        if (now - steppedAt < 90) return
        steppedAt = now
        shots?.step(d)
    }

    override fun onCreate(b: Bundle?) {
        super.onCreate(b)
        id = intent.getStringExtra("game").orEmpty()
        val L = SiteLook
        val root =
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                setBackgroundColor(L.ground)
            }
        nav = NavBar(this, null)
        root.addView(nav, LinearLayout.LayoutParams(-1, L.px(this, 72f).toInt()))
        root.addView(
            View(this).apply { setBackgroundColor((L.line and 0x00FFFFFF) or 0x99000000.toInt()) },
            LinearLayout.LayoutParams(-1, maxOf(1, L.px(this, 1f).toInt())),
        )
        body = FrameLayout(this)
        root.addView(body, LinearLayout.LayoutParams(-1, 0, 1f))
        setContentView(root)
        load()
    }

    private var access: GameAccess? = null
    private var resumed = false

    // Back from the game (Leave keeps the session 5 minutes): the player's session is asked again, so the
    // button becomes Back to your game; the page is laid out anew only when that changed.
    override fun onResume() {
        super.onResume()
        if (!resumed) {
            resumed = true
            return
        }
        val a = access ?: return
        thread {
            val p = runCatching { Api.currentPlay() }
            runOnUiThread {
                if (p.isFailure || p.getOrNull() == play || isFinishing) return@runOnUiThread
                play = p.getOrNull()
                resetBody()
                page(a)
            }
        }
    }

    private fun load() {
        resetBody()
        body.addView(StateScreen.loading(this, "Loading the game"), FrameLayout.LayoutParams(-1, -1))
        thread {
            val result = runCatching { Api.game(id) }
            // The player's own session marks the page's game as theirs; without it the page still opens.
            play = runCatching { Api.currentPlay() }.getOrNull()
            val user = runCatching { Api.me() }.getOrNull()
            if (user != null && !Keys.atLaunch(user.email)) {
                Session.logOut(this)
                return@thread
            }
            runOnUiThread {
                if (isFinishing) return@runOnUiThread
                user?.let { nav.setUser(it.username) }
                show(result)
            }
        }
    }

    // The dot field is the bottom layer of the page, under the banner. The bar above stays solid.
    private fun resetBody() {
        shots = null
        glow = null
        body.removeAllViews()
        body.addView(PixelField(this, 0.5f, 0.7f), FrameLayout.LayoutParams(-1, -1))
    }

    private fun show(result: Result<GameAccess>) {
        resetBody()
        if (result.isFailure) {
            if (onApiError(result.exceptionOrNull()!!)) return
            val back = SiteLook.button(this, "Back to the library").apply { setOnClickListener { finish() } }
            body.addView(
                StateScreen.message(
                    this,
                    StateScreen.Kind.ERROR,
                    "Error!",
                    "This game is not in the library any more.",
                    back,
                ),
                FrameLayout.LayoutParams(-1, -1),
            )
            back.requestFocus()
            return
        }
        access = result.getOrThrow()
        page(access!!)
    }

    // The left column of GamePage.tsx: the name, the facts with the rating, the summary, the actions
    // and the credits. At the TV's width the site is 2xl: five parts of words, seven of the carousel,
    // 80 px of air at each side and 56 px between the columns.
    private fun page(access: GameAccess) {
        val L = SiteLook
        val g = access.game
        val year = g.releaseDate.takeIf { it > 0 }?.toString()
        // The main button (gameAction): back to the game or play; locked, it says why and stays pressable for
        // the focus, doing nothing.
        val mine = play?.gameId == g.id
        val action = gameAction(playState(g, access.mode, access.steam), mine)
        val icon =
            when (action) {
                GameAction.BACK_TO_GAME -> R.drawable.ic_gamepad_2
                GameAction.PLAY -> R.drawable.ic_play
                GameAction.LINK_ON_SITE -> null
                else -> R.drawable.ic_lock
            }
        val btn =
            L.button(
                this,
                gameActionText(action),
                if (action == GameAction.PLAY || action == GameAction.BACK_TO_GAME) SiteLook.Variant.PRIMARY else SiteLook.Variant.OUTLINE,
                icon,
            )
        if (action == GameAction.PLAY || action == GameAction.BACK_TO_GAME) {
            btn.setOnClickListener { startActivity(Intent(this, PlayActivity::class.java).putExtra("game", id)) }
        }
        val under =
            when {
                mine -> playLabel(play!!, null, Api.loginSession)
                else -> gameActionHint(action, g.steamAppId)
            }
        val col =
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                gravity = Gravity.CENTER_VERTICAL
                val yPad = L.px(context, 24f).toInt()
                setPadding(0, yPad, 0, yPad)
                addView(
                    L.body(context, g.name, 60f, L.ink, 700).apply {
                        letterSpacing = -0.03f
                        setLineSpacing(0f, 1.02f)
                    },
                    LinearLayout.LayoutParams(-1, -2),
                )
                val facts = g.genres.take(3) + listOfNotNull(ageTag(g), year)
                if (facts.isNotEmpty()) {
                    addView(
                        LinearLayout(context).apply {
                            orientation = LinearLayout.HORIZONTAL
                            gravity = Gravity.CENTER_VERTICAL
                            if (g.rating > 0) {
                                addView(
                                    L.body(context, String.format(Locale.US, "%.1f", g.rating / 10), 15f, L.ink, 600).apply {
                                        val star = context.getDrawable(R.drawable.ic_star)!!.mutate()
                                        val s = L.px(context, 16f).toInt()
                                        star.setBounds(0, 0, s, s)
                                        star.setTint(L.ember)
                                        setCompoundDrawablesRelative(star, null, null, null)
                                        compoundDrawablePadding = L.px(context, 6f).toInt()
                                    },
                                )
                            }
                            val line = facts.mapIndexed { i, f -> if (i > 0 || g.rating > 0) "  ·  $f" else f }.joinToString("")
                            addView(
                                L.body(context, line, 15f, L.muted).apply {
                                    maxLines = 2
                                    ellipsize = TextUtils.TruncateAt.END
                                },
                                LinearLayout.LayoutParams(0, -2, 1f),
                            )
                        },
                        LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(context, 16f).toInt() },
                    )
                }
                if (g.summary.isNotEmpty()) {
                    addView(
                        L.body(context, g.summary, 17f, (L.ink and 0x00FFFFFF) or 0xD9000000.toInt(), 400).apply {
                            maxLines = 4
                            ellipsize = TextUtils.TruncateAt.END
                            setLineSpacing(0f, 1.6f)
                        },
                        LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(context, 20f).toInt() },
                    )
                }
                val buttonH = L.buttonHeight(context, SiteLook.Variant.PRIMARY)
                val actions = WrapRow(context, L.px(context, 12f).toInt())
                actions.addView(btn, ViewGroup.LayoutParams(-2, buttonH))
                addView(actions, LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(context, 32f).toInt() })
                if (under != null) {
                    addView(
                        L.body(context, under, 14f, L.muted, 600),
                        LinearLayout.LayoutParams(-1, -2).apply {
                            topMargin = L.px(context, 12f).toInt()
                        },
                    )
                }
                // GamePage.tsx: under a playable game, whether a gamepad is in.
                if (canPlay(playState(g, access.mode, access.steam))) {
                    addView(
                        GamepadStatus(context),
                        LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(context, 20f).toInt() },
                    )
                }
                val credits =
                    listOf(
                        "Developer" to g.developer,
                        "Publisher" to g.publisher,
                        "Released" to (year ?: ""),
                    ).filter { it.second.isNotEmpty() }
                if (credits.isNotEmpty()) {
                    addView(
                        WrapRow(context, L.px(context, 32f).toInt()).apply {
                            credits.forEach { (k, v) ->
                                addView(
                                    LinearLayout(context).apply {
                                        orientation = LinearLayout.VERTICAL
                                        // Its own wrap width: the default MATCH_PARENT cut the label to the value's width.
                                        addView(L.body(context, k, 12f, L.faint), LinearLayout.LayoutParams(-2, -2))
                                        addView(
                                            L.body(context, v, 14f, L.ink, 600),
                                            LinearLayout.LayoutParams(-2, -2).apply { topMargin = L.px(context, 4f).toInt() },
                                        )
                                    },
                                )
                            }
                        },
                        LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(context, 32f).toInt() },
                    )
                }
            }
        // Layout.tsx column is max-w 1600, centered, then lg:px-20. The TV site is 1680 CSS px
        // across this screen (tvApp.ts), so the column is a little in from the edges. The frame
        // is the 7fr of that column, and never taller than the screen leaves: 100dvh − the 72 px
        // bar − 11rem, at 16:9 (GamePage.tsx). It sits in the middle of its column (mx-auto).
        val screenW = if (body.width > 0) body.width else resources.displayMetrics.widthPixels
        val screenH = resources.displayMetrics.heightPixels
        val inset = L.px(this, 80f).toInt()
        val column = minOf(screenW, L.px(this, 1600f).toInt())
        val side = (screenW - column) / 2 + inset
        val gap = L.px(this, 56f).toInt()
        val inner = (column - inset * 2).coerceAtLeast(0)
        val textW = (inner - gap).coerceAtLeast(0) * 5 / 12
        val slot = (inner - gap - textW).coerceAtLeast(0)
        val maxW = (((screenH - L.px(this, 72f) - L.px(this, 176f)) * 16f) / 9f).toInt().coerceAtLeast(0)
        val shotW = minOf(slot, maxW)
        // Banner and wash first, so the words and the card land above them.
        layers(g)
        body.addView(col, FrameLayout.LayoutParams(textW, -1).apply { leftMargin = side })
        Motion.rise(col)
        // GamePage.tsx — slides: up to 10 shots at screenshot_huge, else the poster.
        val slides =
            g.screenshots.take(10).map { sized(it, "screenshot_huge") }
                .ifEmpty { if (g.posterUrl.isNotEmpty()) listOf(absoluteUrl(g.posterUrl)) else emptyList() }
        if (slides.isNotEmpty()) {
            val carousel = Screenshots(this, slides)
            shots = carousel
            carousel.onChange = { glowFrom(it) }
            glowFrom(carousel.shownUrl())
            body.addView(
                carousel,
                FrameLayout.LayoutParams(shotW, -2, Gravity.CENTER_VERTICAL).apply {
                    leftMargin = side + textW + gap + (slot - shotW) / 2
                },
            )
            Motion.rise(carousel, 2)
        }
        btn.requestFocus()
    }

    // Bottom to top, over the dot field already in the body: the banner, then the carousel's colour
    // washing across it. The words and the card are added after this, so they stay on top.
    private fun layers(g: Game) {
        val all = g.screenshots
        val bannerUrl = if (all.size > 1) all[minOf(all.size, 10) - 1] else all.firstOrNull() ?: g.posterUrl
        if (bannerUrl.isNotEmpty()) {
            val banner = FadedBanner(this)
            body.addView(banner, FrameLayout.LayoutParams(-1, -1))
            val w = resources.displayMetrics.widthPixels
            val h = resources.displayMetrics.heightPixels * 78 / 100
            ImageLoader.load(bannerProbe, sized(bannerUrl, "1080p"), w, h) { bmp ->
                if (bmp != null && banner.isAttachedToWindow) banner.setImage(bmp)
            }
        }
        val wash = ShotGlow(this)
        glow = wash
        body.addView(wash, FrameLayout.LayoutParams(-1, -1))
    }

    private fun glowFrom(url: String) {
        if (url.isEmpty()) return
        val target = glow
        // The carousel's own size: the shot is in memory already, not fetched a second time at 48×27.
        val (w, h) = Screenshots.shotSize(this)
        ImageLoader.load(glowProbe, url, w, h) { bmp ->
            if (bmp != null && glow === target) target?.setFrom(bmp)
        }
    }

    // A row that wraps, as the site's flex-wrap: credits and the action buttons stay inside the column.
    private class WrapRow(ctx: android.content.Context, private val gap: Int) : ViewGroup(ctx) {
        private val rowGap = SiteLook.px(ctx, 12f).toInt()

        override fun generateDefaultLayoutParams(): LayoutParams =
            ViewGroup.MarginLayoutParams(
                LayoutParams.WRAP_CONTENT,
                LayoutParams.WRAP_CONTENT,
            )

        override fun onMeasure(
            widthMeasureSpec: Int,
            heightMeasureSpec: Int,
        ) {
            val max = MeasureSpec.getSize(widthMeasureSpec)
            var x = 0
            var y = 0
            var rowH = 0
            var any = false
            for (i in 0 until childCount) {
                val c = getChildAt(i)
                if (c.visibility == GONE) continue
                measureOne(c, max)
                if (x > 0 && x + c.measuredWidth > max) {
                    y += rowH + rowGap
                    x = 0
                    rowH = 0
                }
                x += c.measuredWidth + gap
                rowH = maxOf(rowH, c.measuredHeight)
                any = true
            }
            setMeasuredDimension(max, if (any) y + rowH else 0)
        }

        override fun onLayout(
            changed: Boolean,
            l: Int,
            t: Int,
            r: Int,
            b: Int,
        ) {
            val max = r - l
            var x = 0
            var y = 0
            var rowH = 0
            for (i in 0 until childCount) {
                val c = getChildAt(i)
                if (c.visibility == GONE) continue
                if (x > 0 && x + c.measuredWidth > max) {
                    y += rowH + rowGap
                    x = 0
                    rowH = 0
                }
                c.layout(x, y, x + c.measuredWidth, y + c.measuredHeight)
                x += c.measuredWidth + gap
                rowH = maxOf(rowH, c.measuredHeight)
            }
        }

        private fun measureOne(
            c: View,
            max: Int,
        ) {
            val lp = c.layoutParams
            val wSpec =
                if (lp != null && lp.width > 0) {
                    MeasureSpec.makeMeasureSpec(lp.width, MeasureSpec.EXACTLY)
                } else {
                    MeasureSpec.makeMeasureSpec(max, MeasureSpec.AT_MOST)
                }
            val hSpec =
                if (lp != null && lp.height > 0) {
                    MeasureSpec.makeMeasureSpec(lp.height, MeasureSpec.EXACTLY)
                } else {
                    MeasureSpec.makeMeasureSpec(0, MeasureSpec.UNSPECIFIED)
                }
            c.measure(wSpec, hSpec)
        }
    }
}
