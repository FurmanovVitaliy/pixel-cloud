# PixelCloud TV

Native Android TV app: sign in, library, game page, account, play. Video is decoded straight onto the TV's
hardware video layer, bypassing WebView and the GPU compositor.

All commands run from the `tv-native/` directory.

## Debug build

    echo sdk.dir=/path/to/Android/Sdk > local.properties

Tells the build where the Android SDK is. Once.

    mise exec gradle@8.10.2 java@temurin-17 -- gradle assembleDebug

Builds `app/build/outputs/apk/debug/app-debug.apk`.

## Install on a TV

    adb connect <tv-address>
    adb -s <tv-address>:5555 install -r app/build/outputs/apk/debug/app-debug.apk

## Logs

    adb -s <tv-address>:5555 logcat -s PCPLAY PCVIDEO PCRATE PCKEYS PCUPDATE

Session, video (frame rate and delays once a second), bitrate regulator, keys, update.

## Tests

    mise exec gradle@8.10.2 java@temurin-17 -- gradle testDebugUnitTest

Unit tests for the regulator, gamepad, station check and keys (the key code is checked against the site and
`common/trust`).

## Site

The app talks to the site it is built with: `PIXEL_CLOUD_SITE`, e.g. `https://example.com` (the default
when it is not set). The texts that send the player to the site name its host.

## Release build

    PIXEL_CLOUD_SITE=https://<domain> ANDROID_SIGNING_PROPERTIES=<file> \
      deploy/vps/owner/publish.sh tv root@<VPS tunnel address>

`ANDROID_SIGNING_PROPERTIES` names the properties file of the release signing key (`storeFile`,
`storePassword`, `keyAlias`, `keyPassword`), kept outside the repository. When it is unset,
`publish.sh` uses `tv-signing.properties` in the owner directory, which `make-signing-key.sh`
writes. The key must be backed up: without it installed apps cannot be updated, only reinstalled.
