// onTvApp tells the TV app (tv-app/), whose WebView names itself in the user agent: the TV it
// runs on drops frames at the full rate and has no CPU to spare for the home page's clips.
export const onTvApp = (): boolean => typeof navigator !== 'undefined' && /PixelCloudTV\//.test(navigator.userAgent)

// The TV app's own calls into the page (tv-app MainActivity): exit closes the app.
type TvBridge = { exit: () => void }

// exitTvApp closes the TV app; false where the page runs elsewhere or the app is older.
export function exitTvApp(): boolean {
  const bridge = (window as unknown as { PixelCloudTV?: TvBridge }).PixelCloudTV
  if (!bridge) return false
  bridge.exit()
  return true
}

// startTvApp keeps the TV's own keyboard away: it takes the d-pad, lacks symbols and leaves the
// site's pad keyboard (A on a field) unopened. inputmode="none" on a field before it takes the
// focus tells the WebView not to show it.
// The TV's WebView gives the page 960×540 CSS px at a pixel ratio of 2, which the site lays out
// as a tablet at twice the size. At 1680 it gets the desktop layout at the density of a monitor;
// the page column stops at 1600, so the grid's two rows of covers fit the height.
const TV_WIDTH = 1680

export function startTvApp() {
  if (!onTvApp()) return
  document.querySelector('meta[name="viewport"]')?.setAttribute('content', `width=${TV_WIDTH}`)
  const quiet = (e: Event) => {
    const el = e.target
    if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) el.inputMode = 'none'
  }
  document.addEventListener('pointerdown', quiet, true)
  document.addEventListener('focusin', quiet, true)
}
