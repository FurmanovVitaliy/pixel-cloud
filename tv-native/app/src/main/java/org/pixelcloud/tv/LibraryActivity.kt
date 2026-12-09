package org.pixelcloud.tv

import android.content.Intent
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.os.Bundle
import android.view.Gravity
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.view.WindowManager
import android.widget.Button
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import org.pixelcloud.tv.lib.CurrentPlay
import org.pixelcloud.tv.lib.Filters
import org.pixelcloud.tv.lib.PlayState
import org.pixelcloud.tv.lib.SORTS
import org.pixelcloud.tv.lib.STAR_COUNTS
import org.pixelcloud.tv.lib.SortKey
import org.pixelcloud.tv.lib.filterGames
import org.pixelcloud.tv.lib.genresOf
import org.pixelcloud.tv.lib.playLabel
import org.pixelcloud.tv.lib.playState
import org.pixelcloud.tv.lib.starsOf
import org.pixelcloud.tv.lib.yearsOf
import org.pixelcloud.tv.model.Catalog
import org.pixelcloud.tv.model.Mode
import org.pixelcloud.tv.ui.FilterPanel
import org.pixelcloud.tv.ui.GameGrid
import org.pixelcloud.tv.ui.KeyboardSheet
import org.pixelcloud.tv.ui.Motion
import org.pixelcloud.tv.ui.NavBar
import org.pixelcloud.tv.ui.PixelField
import org.pixelcloud.tv.ui.Poller
import org.pixelcloud.tv.ui.SiteLook
import org.pixelcloud.tv.ui.StateScreen
import org.pixelcloud.tv.ui.SteamBar
import org.pixelcloud.tv.ui.TextField
import org.pixelcloud.tv.ui.TvActivity
import java.util.concurrent.atomic.AtomicInteger
import kotlin.concurrent.thread

// The library: the site's look — NavBar on top, the grid of covers or a state screen under it. The filter
// panel comes with E7-E14.
class LibraryActivity : TvActivity() {
    private lateinit var nav: NavBar
    private lateinit var content: FrameLayout
    private lateinit var grid: GameGrid
    private lateinit var search: TextField
    private var catalog: Catalog? = null

    // LibraryPage.tsx — storedSort: the order the player last picked, kept on the device; name by default.
    private val prefs by lazy { getSharedPreferences("library", MODE_PRIVATE) }
    private var sort = SortKey.NAME

    // LibraryPage.tsx — canFilter, mine: in the steam mode the player's own games first, once Steam told which.
    private var mine = false
    private var stepTabs: (Int) -> Unit = {}
    private var picked = listOf<String>()
    private var pickedStars = listOf<Int>()
    private var from: Int? = null
    private var to: Int? = null
    private lateinit var chips: LinearLayout

    // The chips' strip: it scrolls sideways when they outgrow the space and follows the focus.
    private lateinit var chipStrip: android.widget.HorizontalScrollView
    private var play: CurrentPlay? = null

    // A newer fetch drops an older one still in flight. Otherwise a poll started before Unlink
    // can finish after the resume fetch and paint the linked library back.
    private val fetchGen = AtomicInteger()

    // Every 30 s while the library is in sight: the catalog and the player's own session.
    private val poller = Poller { fetchCatalog() }
    private lateinit var area: FrameLayout
    private lateinit var panel: FilterPanel
    private lateinit var body: FrameLayout
    private lateinit var handle: View
    private lateinit var handleBadge: TextView
    private var page: LinearLayout? = null
    private var tabs: LinearLayout? = null
    private var steamBar: SteamBar? = null

    // The search fills this row. When Steam is linked, "Steam · …" and Refresh sit on its right.
    private var toolRow: LinearLayout? = null
    private var refreshing = false
    private var ltDown = false
    private var rtDown = false

    // Where the focus was when the panel opened; it goes back there on close.
    private var before: android.view.View? = null
    private val pagePad by lazy { SiteLook.px(this, 80f).toInt() }
    private val pageGap by lazy { SiteLook.px(this, 24f).toInt() }
    private val panelW by lazy { SiteLook.px(this, 320f).toInt() }

    override fun onCreate(b: Bundle?) {
        super.onCreate(b)
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        val L = SiteLook
        val root =
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                setBackgroundColor(L.ground)
            }
        nav = NavBar(this, NavBar.Section.LIBRARY)
        content = FrameLayout(this)
        grid = GameGrid(this) { startActivity(Intent(this, GameActivity::class.java).putExtra("game", it.id)) }
        grid.isVerticalScrollBarEnabled = false
        grid.isHorizontalScrollBarEnabled = false
        // h-[72px], the site's bar — not 72 dp, which is nearly twice as tall on this TV.
        root.addView(nav, LinearLayout.LayoutParams(-1, L.px(this, 72f).toInt()))
        // border-b border-line/60 under the header. The dot field starts below it.
        root.addView(
            View(this).apply {
                setBackgroundColor((L.line and 0x00FFFFFF) or 0x99000000.toInt())
            },
            LinearLayout.LayoutParams(-1, maxOf(1, L.px(this, 1f).toInt())),
        )
        body = FrameLayout(this)
        body.addView(PixelField(this, 0.5f, 0.3f), FrameLayout.LayoutParams(-1, -1))
        body.addView(content, FrameLayout.LayoutParams(-1, -1))
        panel =
            FilterPanel(this).apply {
                onClose = { closePanel() }
                onClear = { clearFilters() }
                onSlide = { shown -> shift(shown) }
            }
        body.addView(panel, FrameLayout.LayoutParams(panelW, -1, Gravity.START))
        handle = filterHandle()
        body.addView(handle, FrameLayout.LayoutParams(-2, -2, Gravity.START or Gravity.CENTER_VERTICAL))
        root.addView(body, LinearLayout.LayoutParams(-1, 0, 1f))
        // The keyboard sheet lies over the whole screen, so the screen's root is a frame.
        val frame = FrameLayout(this)
        frame.setBackgroundColor(L.ground)
        root.background = null
        frame.addView(root, FrameLayout.LayoutParams(-1, -1))
        setContentView(frame)
        // LibraryPage.tsx: the search over the grid; every letter filters it.
        search = TextField(this, "", secret = false, icon = R.drawable.ic_search, heightPx = 36)
        val sheet = KeyboardSheet(this, frame)
        keyboard = sheet
        search.onOpen = sheet::open
        search.onChange = { refilter() }
        checkUpdate(nav)
        load()
    }

    private fun load() {
        content.removeAllViews()
        content.addView(StateScreen.loading(this, "Loading the library"), FrameLayout.LayoutParams(-1, -1))
        thread {
            val result = runCatching { Api.catalog() }
            val current = runCatching { Api.currentPlay() }
            // The player's name beside the account's icon, as the site's Nav shows it.
            // After an update Android restores this screen, not the login, so the device key is opened here.
            val user = runCatching { Api.me() }.getOrNull()
            if (user != null && !org.pixelcloud.tv.keys.Keys.atLaunch(user.email)) {
                Session.logOut(this)
                return@thread
            }
            runOnUiThread {
                user?.let { nav.setUser(it.username) }
                if (current.isSuccess) play = current.getOrNull()
                show(result)
            }
        }
    }

    private fun show(result: Result<Catalog>) {
        content.removeAllViews()
        if (result.isFailure) {
            val e = result.exceptionOrNull()!!
            if (onApiError(e)) return
            val btn = SiteLook.button(this, "Try again", SiteLook.Variant.PRIMARY)
            btn.setOnClickListener { load() }
            btn.requestFocus()
            content.addView(
                StateScreen.message(
                    this,
                    StateScreen.Kind.ERROR,
                    "Error!",
                    "The library did not load. The hub may be down — try again.",
                    btn,
                ),
                FrameLayout.LayoutParams(-1, -1),
            )
            return
        }
        val L = SiteLook
        val catalog = result.getOrThrow()
        if (catalog.games.isEmpty()) {
            this.catalog = catalog
            content.addView(
                StateScreen.message(
                    this,
                    StateScreen.Kind.EMPTY,
                    "No games yet",
                    "The library fills in once a server is online and has scanned its games.",
                ),
                FrameLayout.LayoutParams(-1, -1),
            )
            return
        }
        this.catalog = catalog
        search.hint = "Search ${catalog.games.size} ${if (catalog.games.size == 1) "game" else "games"}"
        sort = SortKey.of(prefs.getString("sort", null)) ?: SortKey.NAME
        showSort()
        val st = catalog.steam
        val canFilter = catalog.mode == Mode.STEAM && st != null && st.linked && st.visible && !st.unavailable
        val owned = catalog.games.count { playState(it, catalog.mode, st) == PlayState.OWNED }
        mine = canFilter && owned > 0
        stepTabs = {}
        steamBar = null
        val shown = (content.layoutParams as? FrameLayout.LayoutParams)?.leftMargin ?: 0
        val openT = if (panelW == 0) 0f else shown.toFloat() / panelW
        val col =
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                val left = (pagePad + (pageGap - pagePad) * openT).toInt()
                setPadding(left, L.px(this@LibraryActivity, 32f).toInt(), pagePad, 0)
            }
        val tools =
            LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        toolRow = tools
        col.addView(tools, LinearLayout.LayoutParams(-1, -2))
        chips =
            LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
            }
        chipStrip =
            android.widget.HorizontalScrollView(this).apply {
                isHorizontalScrollBarEnabled = false
                isFillViewport = false
                addView(chips, FrameLayout.LayoutParams(-2, -2))
            }
        if (catalog.mode == Mode.STEAM) {
            // Refresh keeps the grid: it only replaces the Steam line. Reloading the page looked like a hang.
            steamBar = SteamBar(this) { refreshSteam() }
            steamBar!!.show(st)
        }
        mountSearch()
        if (canFilter) {
            val row =
                LinearLayout(this).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                }
            val tabRow = LinearLayout(this)
            tabs = tabRow
            tabRow.fillShow(owned, catalog.games.size)
            // Counts come from the catalog on screen: a poll may have replaced the one this row was built with.
            stepTabs = { d ->
                if (mine != (d < 0)) {
                    mine = d < 0
                    val c = this.catalog
                    val own = c?.games?.count { playState(it, c.mode, c.steam) == PlayState.OWNED } ?: 0
                    tabRow.fillShow(own, c?.games?.size ?: 0)
                    refilter()
                }
            }
            row.addView(tabRow, LinearLayout.LayoutParams(-2, -2))
            row.addView(triggerHints(), LinearLayout.LayoutParams(-2, -2).apply { leftMargin = L.px(this@LibraryActivity, 8f).toInt() })
            // TV only: the chips share the tabs' row, so the filters cost the grid no line.
            row.addView(chipStrip, LinearLayout.LayoutParams(0, -2, 1f).apply { leftMargin = L.px(this@LibraryActivity, 24f).toInt() })
            col.addView(row, LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@LibraryActivity, 24f).toInt() })
        } else {
            // No tabs: the chips keep a line of their own under the search.
            col.addView(chipStrip, 1, LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@LibraryActivity, 20f).toInt() })
            steamBar?.let {
                col.addView(it, LinearLayout.LayoutParams(-1, -2).apply { topMargin = L.px(this@LibraryActivity, 24f).toInt() })
            }
        }
        area = FrameLayout(this)
        // A rebuild (Steam linked or unlinked) reuses the grid and the search: out of the old page first,
        // or Android throws "already has a parent" and the app dies.
        (grid.parent as? ViewGroup)?.removeView(grid)
        area.addView(grid, FrameLayout.LayoutParams(-1, -1))
        col.addView(area, LinearLayout.LayoutParams(-1, 0, 1f).apply { topMargin = L.px(this@LibraryActivity, 24f).toInt() })
        page = col
        content.addView(col, FrameLayout.LayoutParams(-1, -1))
        Motion.rise(tools)
        // The covers rise in one after another, as the site's rise with --i up to 12.
        grid.layoutAnimation =
            android.view.animation.LayoutAnimationController(
                android.view.animation.AnimationSet(true).apply {
                    addAnimation(android.view.animation.AlphaAnimation(0f, 1f))
                    addAnimation(android.view.animation.TranslateAnimation(0f, 0f, L.px(this@LibraryActivity, 14f), 0f))
                    duration = 900
                    interpolator = Motion.outExpo
                },
                0.08f,
            )
        refilter()
        if (NavBar.pinSection) nav.focusCurrent() else grid.requestFocus()
    }

    // The linked line ("Steam · …" and Refresh) is the right end of the search row, and the field
    // takes every pixel that is left. A notice is not this line: show() puts it under the row.
    private fun mountSearch() {
        val row = toolRow ?: return
        val bar = steamBar?.takeIf { it.refreshButton.visibility == View.VISIBLE }
        val placed =
            search.parent === row && row.getChildAt(0) === search &&
                if (bar != null) row.childCount == 2 && row.getChildAt(1) === bar else row.childCount == 1
        if (placed) return
        row.removeAllViews()
        (search.parent as? ViewGroup)?.removeView(search)
        search.box.nextFocusLeftId = View.NO_ID
        search.box.nextFocusRightId = View.NO_ID
        if (bar != null) {
            (bar.parent as? android.view.ViewGroup)?.removeView(bar)
            row.addView(search, LinearLayout.LayoutParams(0, -2, 1f))
            row.addView(
                bar,
                LinearLayout.LayoutParams(-2, -2).apply {
                    leftMargin = SiteLook.px(this@LibraryActivity, 16f).toInt()
                },
            )
        } else {
            row.addView(search, LinearLayout.LayoutParams(-1, -2))
        }
    }

    // Asks Steam again and writes the new line onto the catalog. The grid stays; a full reload
    // blanked the page for as long as Steam took.
    private fun refreshSteam() {
        val bar = steamBar ?: return
        if (refreshing) return
        refreshing = true
        bar.show(catalog?.steam, busy = true)
        thread {
            val result = runCatching { Api.refreshSteam() }
            runOnUiThread {
                refreshing = false
                val cur = catalog ?: return@runOnUiThread
                val err = result.exceptionOrNull()
                if (err != null) {
                    if (!onApiError(err)) bar.show(cur.steam, busy = false)
                    return@runOnUiThread
                }
                // Drop a catalog GET that started before Steam answered, so it cannot paint the old line back.
                fetchGen.incrementAndGet()
                applyCatalog(cur.copy(steam = result.getOrThrow()))
            }
        }
    }

    // Tabs exist only while Steam can say which games are owned. That is the chrome a poll must rebuild.
    private fun steamChrome(c: Catalog) = "${c.mode}|${c.steam?.linked == true}|${c.steam?.visible == true}|${c.steam?.unavailable == true}"

    // Paints a catalog over the one on screen. Linking or unlinking rebuilds the tabs and the Steam
    // line, without the loading screen. A poll that does not change that only refreshes counts and cards.
    private fun applyCatalog(c: Catalog) {
        val prev = catalog ?: return
        if (c.games.isEmpty() || prev.games.isEmpty() || steamChrome(prev) != steamChrome(c)) {
            show(Result.success(c))
            return
        }
        catalog = c
        search.hint = "Search ${c.games.size} ${if (c.games.size == 1) "game" else "games"}"
        steamBar?.show(c.steam, busy = refreshing)
        rebindTabs()
        refilter()
    }

    private fun fetchCatalog() {
        val id = fetchGen.incrementAndGet()
        val c = runCatching { Api.catalog() }.getOrNull()
        val p = runCatching { Api.currentPlay() }
        runOnUiThread {
            if (isDestroyed || id != fetchGen.get()) return@runOnUiThread
            if (p.isSuccess) play = p.getOrNull()
            if (refreshing) {
                refilter()
                return@runOnUiThread
            }
            if (c != null) applyCatalog(c) else refilter()
        }
    }

    private fun rebindTabs() {
        val c = catalog ?: return
        val row = tabs ?: return
        val st = c.steam
        val owned = c.games.count { playState(it, c.mode, st) == PlayState.OWNED }
        row.fillShow(owned, c.games.size)
    }

    // Mine/All: the site's tabs in a surface group — the pressed one is a white pill, the other ink at 80%.
    private fun LinearLayout.fillShow(
        owned: Int,
        total: Int,
    ) {
        val had = focusedChild != null
        removeAllViews()
        val L = SiteLook
        val ctx = this@LibraryActivity
        val group =
            LinearLayout(ctx).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                background =
                    GradientDrawable().apply {
                        setColor(L.surface)
                        cornerRadius = L.px(ctx, 10f)
                    }
                val p = L.px(ctx, 4f).toInt()
                setPadding(p, p, p, p)
            }
        for (m in listOf(true, false)) {
            val label = if (m) "My games ($owned)" else "All games ($total)"
            val b = tabButton(label, m == mine)
            b.setOnClickListener {
                mine = m
                fillShow(owned, total)
                refilter()
            }
            group.addView(
                b,
                LinearLayout.LayoutParams(-2, L.px(ctx, 36f).toInt()).apply {
                    // gap-1 between the two tabs. The group's own padding is the inset around them.
                    if (!m) leftMargin = L.px(ctx, 4f).toInt()
                },
            )
            if (had && m == mine) b.requestFocus()
        }
        addView(group, LinearLayout.LayoutParams(-2, -2))
    }

    // The site's tab: 36 px tall, 16 px padding, 13 px text; the pressed one is a white pill, the other ink
    // at 80% on the surface. The focus ring marks the focused one.
    private fun tabButton(
        label: String,
        on: Boolean,
    ): Button {
        val L = SiteLook
        val ctx = this
        val b = Button(ctx)
        b.text = label
        b.isAllCaps = false
        b.typeface = L.font(ctx, 600)
        b.textSize = L.textPx(ctx, 13f)
        b.stateListAnimator = null
        b.minHeight = 0
        b.minimumHeight = 0
        b.minWidth = 0
        b.minimumWidth = 0
        val p = L.px(ctx, 16f).toInt()
        b.setPadding(p, 0, p, 0)
        // The fill stays while focused. A stroke-only focused state hid the white pill and left the
        // dark label on the dark group, so the tab looked like it had lost its colour.
        b.setTextColor(if (on) L.ground else (L.ink and 0x00FFFFFF) or 0xCC000000.toInt())
        b.background =
            GradientDrawable().apply {
                cornerRadius = L.px(ctx, 8f)
                setColor(if (on) L.ink else Color.TRANSPARENT)
            }
        // After the background: the theme tints a Button and can put its own padding back.
        b.backgroundTintList = null
        b.setPadding(p, 0, p, 0)
        return b
    }

    // LT / RT beside the tabs, as the site's PadHint pair.
    private fun triggerHints() =
        LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            isFocusable = false
            addView(SiteLook.padHint(this@LibraryActivity, "LT"))
            addView(
                SiteLook.padHint(this@LibraryActivity, "RT"),
                LinearLayout.LayoutParams(-2, -2).apply {
                    leftMargin = SiteLook.px(this@LibraryActivity, 4f).toInt()
                },
            )
        }

    private fun refilter() {
        val c = catalog ?: return
        val pool = if (mine) c.games.filter { playState(it, c.mode, c.steam) == PlayState.OWNED } else c.games
        panel.setGenres(genresOf(pool), picked) { g ->
            picked = if (g in picked) picked - g else picked + g
            refilter()
        }
        panel.setStars(STAR_COUNTS.map { n -> pool.count { starsOf(it) == n } }, pickedStars) { n ->
            pickedStars = if (n in pickedStars) pickedStars - n else pickedStars + n
            refilter()
        }
        panel.setYears(yearsOf(pool), from, to) { f, t ->
            from = f
            to = t
            refilter()
        }
        val shown = filterGames(pool, Filters(query = search.value, genres = picked, from = from, to = to, stars = pickedStars), sort)
        panel.update(shown.size, picked.isNotEmpty() || pickedStars.isNotEmpty() || from != null || to != null)
        updateHandle()
        grid.show(c.copy(games = shown), play, play?.let { playLabel(it, null, Api.loginSession) })
        // LibraryPage.tsx: nothing of the player's own, or nothing matching, says so under the bar.
        while (area.childCount > 1) area.removeViewAt(1)
        val empty =
            when {
                mine && pool.isEmpty() ->
                    StateScreen.message(
                        this,
                        StateScreen.Kind.EMPTY,
                        "None of your games yet",
                        "The servers have none of the games your Steam account owns.",
                        SiteLook.button(this, "Show all games", SiteLook.Variant.GHOST).apply {
                            setOnClickListener {
                                mine = false
                                refilter()
                            }
                        },
                    )
                shown.isEmpty() ->
                    StateScreen.message(
                        this,
                        StateScreen.Kind.EMPTY,
                        "No results found",
                        "We can't find any game matching your search.",
                        SiteLook.button(
                            this,
                            "Clear filters",
                            SiteLook.Variant.GHOST,
                            R.drawable.ic_x,
                        ).apply { setOnClickListener { clearFilters(query = true) } },
                    )
                else -> null
            }
        grid.visibility = if (empty == null) android.view.View.VISIBLE else android.view.View.GONE
        if (empty != null) area.addView(empty, FrameLayout.LayoutParams(-1, -1))
        showChips()
    }

    // The chips of the filters in force: A on one takes it off; Clear all takes them all.
    private fun showChips() {
        val had = chips.indexOfChild(chips.focusedChild)
        chips.removeAllViews()
        val gap = SiteLook.px(this, 8f).toInt()
        val h = SiteLook.px(this, 32f).toInt()

        fun add(v: android.view.View) = chips.addView(v, LinearLayout.LayoutParams(-2, h).apply { rightMargin = gap })
        for (g in picked) add(
            SiteLook.chip(this, g).apply {
                setOnClickListener {
                    picked = picked - g
                    refilter()
                }
            },
        )
        for (n in pickedStars) add(
            SiteLook.chip(this, "$n ★").apply {
                setOnClickListener {
                    pickedStars = pickedStars - n
                    refilter()
                }
            },
        )
        if (from != null || to != null) {
            val label =
                if (from != null && to != null) {
                    (if (from == to) "$from" else "$from–$to")
                } else if (from != null) {
                    "From $from"
                } else {
                    "Until $to"
                }
            add(
                SiteLook.chip(this, label).apply {
                    setOnClickListener {
                        from = null
                        to = null
                        refilter()
                    }
                },
            )
        }
        if (chips.childCount > 0) {
            add(
                Button(this).apply {
                    text = "Clear all"
                    isAllCaps = false
                    textSize = SiteLook.textPx(this@LibraryActivity, 13f)
                    typeface = SiteLook.font(this@LibraryActivity, 600)
                    gravity = Gravity.CENTER_VERTICAL
                    setTextColor(
                        ColorStateList(
                            arrayOf(intArrayOf(android.R.attr.state_focused), intArrayOf()),
                            intArrayOf(SiteLook.ink, SiteLook.muted),
                        ),
                    )
                    stateListAnimator = null
                    background = null
                    backgroundTintList = null
                    minHeight = 0
                    minimumHeight = 0
                    minWidth = 0
                    minimumWidth = 0
                    val pad = SiteLook.px(this@LibraryActivity, 8f).toInt()
                    setPadding(pad, 0, pad, 0)
                    setOnClickListener { clearFilters() }
                },
            )
        }
        chipStrip.visibility = if (chips.childCount > 0) android.view.View.VISIBLE else android.view.View.GONE
        // A chip that was focused stays focused. Anything else — the search, the panel — keeps
        // the focus it has. The grid takes it only when that focus just disappeared.
        when {
            had >= 0 && chips.childCount > 0 -> chips.getChildAt(minOf(had, chips.childCount - 1))?.requestFocus()
            had >= 0 || currentFocus == null -> grid.requestFocus()
        }
    }

    // clearFilters takes off the panel's filters; the empty result's Clear filters the search too, as the
    // site's setParams({}).
    private fun clearFilters(query: Boolean = false) {
        picked = emptyList()
        pickedStars = emptyList()
        from = null
        to = null
        if (query) search.value = ""
        refilter()
    }

    // A newer APK on the site: a button beside the account (UpdateButton).
    private fun checkUpdate(nav: NavBar) {
        org.pixelcloud.tv.ui.UpdateButton.check(this) { version ->
            val btn = SiteLook.button(this, "Update $version", SiteLook.Variant.GHOST)
            btn.minimumHeight = SiteLook.buttonHeight(this, SiteLook.Variant.GHOST)
            btn.backgroundTintList = null
            org.pixelcloud.tv.ui.UpdateButton.install(this, btn)
            nav.setExtra(btn)
        }
    }

    // The panel's Sort by: A picks the order and keeps it on the device.
    private fun showSort(): Unit =
        panel.setSort(SORTS.map { it.key to it.label }, sort.key) { key ->
            sort = SortKey.of(key) ?: SortKey.NAME
            prefs.edit().putString("sort", sort.key).apply()
            showSort()
            refilter()
        }

    // LibraryPage.tsx — pad:edge: left in the grid's first column slides the panel in.
    private fun openPanel() {
        if (panel.visibility == View.VISIBLE) return
        before = currentFocus
        panel.open()
    }

    private fun closePanel() {
        panel.hide()
        (before?.takeIf { it.isAttachedToWindow } ?: grid).requestFocus()
    }

    // The cards move right by however much of the panel is showing, so the drawer does not cover them.
    private fun shift(shown: Int) {
        val lp = content.layoutParams as? FrameLayout.LayoutParams ?: return
        if (lp.leftMargin != shown) {
            lp.leftMargin = shown
            content.layoutParams = lp
        }
        val t = if (panelW == 0) 0f else shown.toFloat() / panelW
        val left = (pagePad + (pageGap - pagePad) * t).toInt()
        page?.takeIf { it.isAttachedToWindow }?.let { p ->
            if (p.paddingLeft != left) p.setPadding(left, p.paddingTop, p.paddingRight, p.paddingBottom)
        }
        if (::handle.isInitialized) handle.visibility = if (shown > 0) View.INVISIBLE else View.VISIBLE
    }

    private fun updateHandle() {
        if (!::handleBadge.isInitialized) return
        val n = picked.size + pickedStars.size + if (from != null || to != null) 1 else 0
        handleBadge.text = n.toString()
        handleBadge.visibility = if (n > 0) View.VISIBLE else View.GONE
    }

    // The site's left-edge cue: sliders and the sort mark, with the count of filters in force.
    private fun filterHandle(): View {
        val L = SiteLook
        val icon = L.px(this, 18f).toInt()
        val r = L.px(this, 12f)

        fun glyph(res: Int) =
            ImageView(this).apply {
                setImageResource(res)
                setColorFilter(L.muted)
                scaleType = ImageView.ScaleType.CENTER_INSIDE
            }
        val badgeSize = L.px(this, 16f).toInt()
        handleBadge =
            TextView(this).apply {
                textSize = L.textPx(this@LibraryActivity, 10f)
                typeface = L.font(this@LibraryActivity, 700)
                setTextColor(L.ground)
                gravity = Gravity.CENTER
                visibility = View.GONE
                background =
                    GradientDrawable().apply {
                        shape = GradientDrawable.OVAL
                        setColor(L.ember)
                    }
            }
        val sliders =
            FrameLayout(this).apply {
                clipChildren = false
                addView(glyph(R.drawable.ic_sliders_horizontal), FrameLayout.LayoutParams(icon, icon))
                addView(
                    handleBadge,
                    FrameLayout.LayoutParams(badgeSize, badgeSize, Gravity.TOP or Gravity.END).apply {
                        topMargin = -L.px(this@LibraryActivity, 6f).toInt()
                        rightMargin = -L.px(this@LibraryActivity, 8f).toInt()
                    },
                )
            }
        return LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_HORIZONTAL
            clipChildren = false
            clipToPadding = false
            val px = L.px(this@LibraryActivity, 10f).toInt()
            val py = L.px(this@LibraryActivity, 16f).toInt()
            setPadding(px, py, px, py)
            val stroke = maxOf(1, L.px(this@LibraryActivity, 1f).toInt())
            background =
                GradientDrawable().apply {
                    setColor(0xB3202020.toInt())
                    cornerRadii = floatArrayOf(0f, 0f, r, r, r, r, 0f, 0f)
                    setStroke(stroke, L.line)
                }
            // border-l-0: the left stroke sits off the screen edge.
            translationX = -stroke.toFloat()
            addView(sliders, LinearLayout.LayoutParams(icon, icon))
            addView(
                glyph(R.drawable.ic_arrow_down_up),
                LinearLayout.LayoutParams(icon, icon).apply {
                    topMargin = L.px(this@LibraryActivity, 16f).toInt()
                },
            )
            // A cue only. On API 26 a clickable view is focusable, and the D-pad would stop here.
            // The panel opens from DPAD_LEFT on the first grid column.
            isClickable = false
            isFocusable = false
            isFocusableInTouchMode = false
            importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO
            descendantFocusability = ViewGroup.FOCUS_BLOCK_DESCENDANTS
        }
    }

    override fun dispatchKeyEvent(e: KeyEvent): Boolean {
        PadMap.note(e.device)
        NavBar.noteKey(e)
        if (keyboard?.isOpen != true && nav.onKey(e)) return true
        if (keyboard?.isOpen != true && (e.keyCode == KeyEvent.KEYCODE_BUTTON_L2 || e.keyCode == KeyEvent.KEYCODE_BUTTON_R2)) {
            if (e.action == KeyEvent.ACTION_DOWN && e.repeatCount == 0) stepTabs(if (e.keyCode == KeyEvent.KEYCODE_BUTTON_L2) -1 else 1)
            return true
        }
        if (keyboard?.isOpen != true && e.action == KeyEvent.ACTION_DOWN) {
            val f = currentFocus
            if (panel.visibility == View.VISIBLE) {
                if (e.keyCode == KeyEvent.KEYCODE_BACK || e.keyCode == KeyEvent.KEYCODE_BUTTON_B ||
                    (e.keyCode == KeyEvent.KEYCODE_DPAD_RIGHT && f != null && panel.atRightEdge(f))
                ) {
                    closePanel()
                    return true
                }
            } else if (e.keyCode == KeyEvent.KEYCODE_DPAD_LEFT && f === grid && grid.count > 0 &&
                grid.selectedItemPosition % grid.numColumns == 0
            ) {
                openPanel()
                return true
            }
        }
        return super.dispatchKeyEvent(e)
    }

    // Many pads send LT/RT as axes and never as keys. A rising edge switches the tabs once.
    override fun dispatchGenericMotionEvent(e: MotionEvent): Boolean {
        if (keyboard?.isOpen != true && e.action == MotionEvent.ACTION_MOVE) {
            val left = e.getAxisValue(MotionEvent.AXIS_LTRIGGER) > 0.55f || e.getAxisValue(MotionEvent.AXIS_BRAKE) > 0.55f
            val right = e.getAxisValue(MotionEvent.AXIS_RTRIGGER) > 0.55f || e.getAxisValue(MotionEvent.AXIS_GAS) > 0.55f
            if (left && !ltDown) stepTabs(-1)
            if (right && !rtDown) stepTabs(1)
            ltDown = left
            rtDown = right
        }
        return super.dispatchGenericMotionEvent(e)
    }

    override fun onResume() {
        super.onResume()
        // Coming back from Account (or from linking Steam on the site) must read /games again.
        // The first open already loads in load(), the player's session with it; the poll waits a period.
        // A second fetch right away repainted the grid in the middle of its rise and left stale cards on it.
        if (catalog != null) thread { fetchCatalog() }
        poller.start(immediate = false)
        if (NavBar.pinSection) nav.post { if (NavBar.pinSection) nav.focusCurrent() }
    }

    override fun onPause() {
        poller.stop()
        super.onPause()
    }

    // The grid will be the first screen's anchor: Back is the app's exit.
    override fun onKeyDown(
        keyCode: Int,
        event: KeyEvent,
    ): Boolean {
        if (keyCode == KeyEvent.KEYCODE_BACK) {
            finishAffinity()
            return true
        }
        return super.onKeyDown(keyCode, event)
    }
}
