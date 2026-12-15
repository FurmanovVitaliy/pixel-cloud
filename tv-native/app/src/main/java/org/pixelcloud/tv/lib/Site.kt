package org.pixelcloud.tv.lib

import org.pixelcloud.tv.BuildConfig

// The site's address as the TV names it to the player, without its scheme. The build sets the site
// (PIXEL_CLOUD_SITE, see app/build.gradle).
val SITE_HOST: String = siteHost(BuildConfig.SITE)

fun siteHost(site: String): String = site.substringAfter("://").trimEnd('/')
