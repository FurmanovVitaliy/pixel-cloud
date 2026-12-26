import { useEffect, useState } from 'react'
import { focusOf } from './bannerFocus'

// Steam's own banner of a game, the wide picture its library shows over the game's page.
const BASE = 'https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/'
const WIDTH = 1920

// focus is where its main figure stands, from 0 at the left edge to 1 at the right.
interface Banner {
  url: string
  focus: number
}

const known = new Map<string, Banner | null>()

function load(steamAppId: number, file: string) {
  const url = BASE + steamAppId + '/' + file
  return new Promise<Banner | null>((done) => {
    const img = new Image()
    // The focus reads its pixels, so the one cached answer has to allow that.
    img.crossOrigin = 'anonymous'
    // The largest picture of the page: not after the covers, as a picture made in a script would be.
    img.fetchPriority = 'high'
    img.onload = () => done({ url, focus: focusOf(steamAppId, img) })
    img.onerror = () => done(null)
    img.src = url
  })
}

// useBanner gives the banner once it is loaded: undefined until then, null when Steam has none.
// A large screen gets the double size, which older games do not have.
export function useBanner(steamAppId?: number) {
  const [, setLoaded] = useState('')
  const large = window.innerWidth * window.devicePixelRatio > WIDTH
  const key = steamAppId ? steamAppId + (large ? '@2' : '') : ''
  useEffect(() => {
    if (!steamAppId || !key || known.has(key)) return
    let live = true
    void (async () => {
      const sizes = large ? ['library_hero_2x.jpg', 'library_hero.jpg'] : ['library_hero.jpg']
      let found: Banner | null = null
      for (const file of sizes) found ??= await load(steamAppId, file)
      known.set(key, found)
      if (live) setLoaded(key)
    })()
    return () => {
      live = false
    }
  }, [key, large, steamAppId])
  return key ? known.get(key) : null
}
