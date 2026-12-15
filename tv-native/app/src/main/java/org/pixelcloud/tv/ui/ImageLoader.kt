package org.pixelcloud.tv.ui

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.os.Handler
import android.os.Looper
import android.util.LruCache
import android.widget.ImageView
import okhttp3.Request
import org.pixelcloud.tv.Api
import org.pixelcloud.tv.lib.sampleSize
import java.util.concurrent.Executors

// ImageLoader puts the library's covers and screenshots into views: kept in memory, fetched four at a
// time, decoded no bigger than the view needs. A view reused for another picture meanwhile keeps the new one.
object ImageLoader {
    private val memory =
        object : LruCache<String, Bitmap>((Runtime.getRuntime().maxMemory() / 8 / 1024).toInt()) {
            override fun sizeOf(
                key: String,
                value: Bitmap,
            ) = value.byteCount / 1024
        }
    private val pool = Executors.newFixedThreadPool(4)
    private val main = Handler(Looper.getMainLooper())

    fun load(
        view: ImageView,
        url: String,
        reqW: Int,
        reqH: Int,
        done: (Bitmap?) -> Unit = {},
    ) {
        view.tag = url
        val key = "$url@${reqW}x$reqH"
        memory.get(key)?.let {
            view.setImageBitmap(it)
            done(it)
            return
        }
        view.setImageDrawable(null)
        if (url.isEmpty()) {
            done(null)
            return
        }
        pool.execute {
            val bmp = runCatching { fetch(url, reqW, reqH) }.getOrNull()
            if (bmp != null) memory.put(key, bmp)
            main.post {
                if (view.tag != url) return@post
                if (bmp != null) view.setImageBitmap(bmp)
                done(bmp)
            }
        }
    }

    // prefetch puts a picture in memory before a view asks for it (the carousel's next shot).
    fun prefetch(
        url: String,
        reqW: Int,
        reqH: Int,
    ) {
        val key = "$url@${reqW}x$reqH"
        if (url.isEmpty() || memory.get(key) != null) return
        pool.execute {
            if (memory.get(key) == null) runCatching { fetch(url, reqW, reqH) }.getOrNull()?.let { memory.put(key, it) }
        }
    }

    private fun fetch(
        url: String,
        reqW: Int,
        reqH: Int,
    ): Bitmap? {
        val bytes =
            Api.http.newCall(Request.Builder().url(url).build()).execute().use {
                if (!it.isSuccessful) return null
                it.body?.bytes() ?: return null
            }
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
        val opts = BitmapFactory.Options().apply { inSampleSize = sampleSize(bounds.outWidth, bounds.outHeight, reqW, reqH) }
        return BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opts)
    }
}
