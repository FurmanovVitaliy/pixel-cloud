import { sized } from '@/shared/api/games'

// The size of a screenshot in the carousel of the game's page, which takes the width of an upright screen
// and three fifths of a wide one. The press on a cover loads the first one ahead and the page shows it:
// both ask here, so the picture is loaded once.
export const largeShot = (url: string) => {
  const { innerWidth: width, innerHeight: height, devicePixelRatio } = window
  const drawn = width * (width > height ? 0.6 : 1) * devicePixelRatio
  return sized(url, drawn > 1280 ? '1080p' : 'screenshot_huge')
}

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

// Loads a picture ahead of the moment it is shown.
export function preloadPicture(url: string) {
  if (loading.has(url)) return
  loading.add(url)
  const img = new Image()
  img.decoding = 'async'
  img.src = url
  void img.decode().catch(() => {})
}
