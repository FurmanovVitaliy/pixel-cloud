import { sized } from '@/shared/api/games'

// How many pixels of this screen a picture takes, by the share of the width it has on a wide window and on
// an upright one.
function drawn(wide: number, upright: number) {
  const { innerWidth: width, innerHeight: height, devicePixelRatio } = window
  return width * (width > height ? wide : upright) * devicePixelRatio
}

// The size of a screenshot in the carousel of the game's page, which takes the width of an upright screen
// and three fifths of a wide one. The press on a cover loads the first one ahead and the page shows it:
// both ask here, so the picture is loaded once.
export const largeShot = (url: string) => sized(url, drawn(0.6, 1) > 1280 ? '1080p' : 'screenshot_huge')

// The first and largest screenshot of the library's Split view, which takes two fifths of a wide screen and
// three of an upright one. Up to a third wider than itself the small copy still looks right there; Steam has
// no size between it and 1920.
export const splitShot = (url: string) => sized(url, drawn(0.4, 0.6) > 780 ? 'screenshot_huge' : 'screenshot_med')

// Steam's screenshots are named ss_…, IGDB's sc…; what is left is drawn art, and that is where the logos
// and the slogans are.
const isShot = (url: string) => /\/(ss_|sc[0-9a-z]{2,6}\.)/.test(url)

const MAX_SHOTS = 10
// Fewer screenshots than this make a poor carousel: the art fills it.
const ENOUGH = 3

// What to show of the game: the game itself and no art.
export function screenshotsOf(pictures: string[] = []) {
  const played = pictures.filter(isShot)
  return played.length < ENOUGH ? pictures : played
}

// The game's page also has a picture behind it: the first art. A game with no art gives its first
// screenshot, and one with a single picture shows it in both places.
export function gamePictures(pictures: string[] = []) {
  const back = pictures.find((url) => !isShot(url)) ?? pictures[0]
  const rest = screenshotsOf(pictures).filter((url) => url !== back)
  return { back, shots: (rest.length ? rest : pictures).slice(0, MAX_SHOTS) }
}

const loading = new Set<string>()
const loaded = new Set<string>()

// Whether a picture has been here already: a page may show it at once and not wait for it.
export const pictureLoaded = (url?: string) => !!url && loaded.has(url)
export const keepLoaded = (url: string) => void loaded.add(url)

// Loads a picture ahead of the moment it is shown.
export function preloadPicture(url: string) {
  if (loading.has(url)) return
  loading.add(url)
  const img = new Image()
  img.decoding = 'async'
  img.src = url
  img.decode().then(
    () => keepLoaded(url),
    () => {},
  )
}
