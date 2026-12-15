package org.pixelcloud.tv.lib

// The codec the app asks the station for first. Not AV1: the station's AV1 encoder starves
// gamescope's PipeWire stream of buffers, and its capture fails under a heavy game (Stalker 2 sessions
// ended within minutes, H.265 ones ran on). The browser asks for H.265 too.
const val PLAY_CODEC = "H265"
