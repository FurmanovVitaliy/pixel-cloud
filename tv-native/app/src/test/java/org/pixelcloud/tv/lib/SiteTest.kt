package org.pixelcloud.tv.lib

import org.junit.Assert.assertEquals
import org.junit.Test

class SiteTest {
    @Test fun theHostIsTheSiteWithoutItsScheme() {
        assertEquals("example.com", siteHost("https://example.com"))
        assertEquals("example.com", siteHost("https://example.com/"))
        assertEquals("localhost:8443", siteHost("http://localhost:8443"))
    }
}
