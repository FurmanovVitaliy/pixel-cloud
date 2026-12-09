package org.pixelcloud.tv.lib

import org.junit.Assert.assertEquals
import org.junit.Test

class SiteScaleTest {
    @Test fun aFullHdWindowAtDensityTwoKeepsTheOldScale() {
        assertEquals(960f / 1680f, siteScale(1920, 2f), 0f)
    }

    @Test fun aSiteSizeFillsTheWindowInPixels() {
        val density = 213f / 160f
        val width = 1920
        assertEquals(width / SITE_WIDTH, siteScale(width, density) * density, 0.0001f)
        assertEquals(1280 / SITE_WIDTH, siteScale(1280, density) * density, 0.0001f)
    }

    @Test fun aMissingWindowFallsBackToTheDefaultScale() {
        assertEquals(960f / SITE_WIDTH, siteScale(0, 2f), 0f)
        assertEquals(960f / SITE_WIDTH, siteScale(1920, 0f), 0f)
    }
}
