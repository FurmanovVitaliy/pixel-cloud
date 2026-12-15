package org.pixelcloud.tv.ui

import android.content.Context
import android.content.res.ColorStateList
import android.hardware.input.InputManager
import android.os.Handler
import android.os.Looper
import android.text.TextUtils
import android.view.Gravity
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import org.pixelcloud.tv.PadMap
import org.pixelcloud.tv.R

// GamepadStatus.tsx: "Gamepad ready: <name>" in the ok colour once a pad is in, else the site's line that
// the game wants one. The icon is its own view, flush with the play button; a compound drawable that
// never drew still kept its padding and pushed the words right.
class GamepadStatus(ctx: Context) : LinearLayout(ctx) {
    private val input = ctx.getSystemService(Context.INPUT_SERVICE) as InputManager
    private val icon = ImageView(ctx)
    private val label =
        TextView(ctx).apply {
            textSize = SiteLook.textPx(ctx, 14f)
            typeface = SiteLook.font(ctx, 500)
        }
    private val listener =
        object : InputManager.InputDeviceListener {
            override fun onInputDeviceAdded(id: Int) = update()

            override fun onInputDeviceRemoved(id: Int) = update()

            override fun onInputDeviceChanged(id: Int) = update()
        }

    init {
        orientation = HORIZONTAL
        gravity = Gravity.TOP
        val s = SiteLook.px(ctx, 18f).toInt()
        addView(icon, LayoutParams(s, s))
        addView(label, LayoutParams(-2, -2).apply { leftMargin = SiteLook.px(ctx, 10f).toInt() })
        update()
    }

    // Only an EXACTLY width (the game page, match_parent) wraps the long sentence in the column.
    // AT_MOST still carries the parent's full width: treating it as given made the play-start
    // line as wide as the screen, so "Gamepad ready" sat on the left while the title stayed centred.
    override fun onMeasure(
        widthMeasureSpec: Int,
        heightMeasureSpec: Int,
    ) {
        val gap = (label.layoutParams as LayoutParams).leftMargin
        val iconW = (icon.layoutParams as LayoutParams).width
        val mode = MeasureSpec.getMode(widthMeasureSpec)
        val given = MeasureSpec.getSize(widthMeasureSpec)
        label.layoutParams.width =
            if (mode == MeasureSpec.EXACTLY && given > iconW + gap) {
                given - iconW - gap
            } else {
                LayoutParams.WRAP_CONTENT
            }
        super.onMeasure(widthMeasureSpec, heightMeasureSpec)
    }

    private fun update() {
        val pad = PadMap.shownPad()
        val color = if (pad != null) SiteLook.ok else SiteLook.muted
        label.setTextColor(color)
        icon.imageTintList = ColorStateList.valueOf(color)
        icon.setImageResource(R.drawable.ic_gamepad_2)
        if (pad != null) {
            label.text = "Gamepad ready: " + PadMap.padTitle(pad.name)
            label.maxLines = 1
            label.ellipsize = TextUtils.TruncateAt.END
        } else {
            label.text = "PixelCloud plays with a gamepad only. Connect one and press any button."
            label.maxLines = 3
            label.ellipsize = null
        }
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        input.registerInputDeviceListener(listener, Handler(Looper.getMainLooper()))
        update()
    }

    override fun onDetachedFromWindow() {
        input.unregisterInputDeviceListener(listener)
        super.onDetachedFromWindow()
    }
}
