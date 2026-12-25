import { useSyncExternalStore } from 'react'
import { LOGO_MAX_W, trimLogo, type TrimmedLogo } from './logoTrim'
import type { LogoDone, LogoJob } from './logoWorker'

export interface LogoSource {
  logoUrl?: string
  steamAppId?: number
}

const SGDB = 'https://cdn2.steamgriddb.com/logo/'
// The finished logos of earlier visits: an original can weigh ten megabytes.
const STORE = 'pixelcloud-logos-1'
// A small copy may be drawn this much larger than it is before the original is worth its bytes.
const STRETCH = 1.4

// null: the game has no logo.
const known = new Map<string, TrimmedLogo | null>()
const asked = new Map<string, Promise<void>>()
const listeners = new Set<() => void>()

const keyOf = ({ logoUrl, steamAppId }: LogoSource) => `${logoUrl ?? ''}|${steamAppId ?? ''}`

function tell(key: string, logo: TrimmedLogo | null) {
  known.set(key, logo)
  for (const listener of listeners) listener()
}

function loadImage(url: string, cors: boolean): Promise<HTMLImageElement | null> {
  return new Promise((resolve) => {
    const img = new Image()
    if (cors) img.crossOrigin = 'anonymous'
    img.onload = () => resolve(img)
    img.onerror = () => resolve(null)
    img.src = url
  })
}

const waiting = new Map<number, (logo: TrimmedLogo | null) => void>()
let worker: Worker | undefined
let jobs = 0

function inWorker(job: Omit<LogoJob, 'id'>): Promise<TrimmedLogo | null> {
  if (!worker) {
    worker = new Worker(new URL('./logoWorker.ts', import.meta.url), { type: 'module' })
    worker.addEventListener('message', ({ data }: MessageEvent<LogoDone>) => {
      waiting.get(data.id)?.(data.logo)
      waiting.delete(data.id)
    })
    // It did not start: nobody will answer.
    worker.addEventListener('error', () => {
      for (const done of waiting.values()) done(null)
      waiting.clear()
    })
  }
  const id = ++jobs
  return new Promise((done) => {
    waiting.set(id, done)
    worker!.postMessage({ id, ...job }, job.bitmap ? [job.bitmap] : [])
  })
}

function onPage(img: HTMLImageElement): TrimmedLogo | null {
  try {
    const canvas = trimLogo(img, img.naturalWidth, img.naturalHeight, (width, height) =>
      Object.assign(document.createElement('canvas'), { width, height }),
    )
    if (!(canvas instanceof HTMLCanvasElement)) return null
    return { src: canvas.toDataURL('image/png'), width: canvas.width, height: canvas.height }
  } catch {
    return null
  }
}

const hasWorker = () => typeof Worker === 'function' && typeof OffscreenCanvas === 'function'

// own: an address of the site itself, which the worker may fetch.
async function cutOut(url: string, own: boolean, low = false): Promise<TrimmedLogo | null> {
  if (own && hasWorker()) return inWorker({ url, low })
  const img = await loadImage(url, true)
  if (!img) return null
  return hasWorker() ? inWorker({ bitmap: await createImageBitmap(img) }) : onPage(img)
}

async function kept(key: string): Promise<TrimmedLogo | undefined> {
  try {
    const answer = await (await caches.open(STORE)).match('/' + encodeURIComponent(key))
    return answer && ((await answer.json()) as TrimmedLogo)
  } catch {
    return undefined // no storage in a private window: the logo is made again
  }
}

async function keep(key: string, logo: TrimmedLogo) {
  try {
    await (await caches.open(STORE)).put('/' + encodeURIComponent(key), new Response(JSON.stringify(logo)))
  } catch {
    // full or absent storage
  }
}

const idle = () =>
  new Promise<void>((done) => {
    if (typeof window.requestIdleCallback === 'function') window.requestIdleCallback(() => done(), { timeout: 3000 })
    else window.setTimeout(done, 1000)
  })

// Whether a small copy is enough for the widest place this screen gives a logo.
function enough(logo: TrimmedLogo) {
  const { innerWidth: width, innerHeight: height, devicePixelRatio } = window
  const drawn = width * (width > height ? 0.4 : 0.8) * Math.min(2, devicePixelRatio)
  const saving = (navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData
  return saving || Math.min(LOGO_MAX_W, drawn) <= logo.width * STRETCH
}

// Known only by the small copy so far.
const soft = new Set<string>()

const original = ({ logoUrl = '' }: LogoSource, low = false) =>
  cutOut(logoUrl.replace(SGDB, '/game-logo/'), logoUrl.startsWith(SGDB), low)

async function findFirst(key: string, source: LogoSource): Promise<void> {
  const { logoUrl, steamAppId } = source
  const before = await kept(key)
  if (before) return tell(key, before)
  if (logoUrl) {
    // SteamGridDB does not let a page read its pictures, so the site's own server passes them on.
    const small = logoUrl.startsWith(SGDB) && (await cutOut(logoUrl.replace(SGDB, '/game-logo_thumb/'), true))
    if (small) {
      soft.add(key)
      return tell(key, small)
    }
    const logo = await original(source)
    if (logo) {
      tell(key, logo)
      return keep(key, logo)
    }
    // Where the server does not, SteamGridDB's own small copy is shown as it is.
    const src = logoUrl.replace(SGDB, SGDB.replace('/logo/', '/logo_thumb/'))
    const plain = await loadImage(src, false)
    if (plain) return tell(key, { src, width: plain.naturalWidth, height: plain.naturalHeight })
  }
  if (steamAppId) {
    const base = `https://cdn.akamai.steamstatic.com/steam/apps/${steamAppId}`
    const logo = (await cutOut(`${base}/logo_2x.png`, false)) ?? (await cutOut(`${base}/logo.png`, false))
    tell(key, logo)
    if (logo) await keep(key, logo)
    return
  }
  tell(key, null)
}

async function sharpen(key: string, source: LogoSource): Promise<void> {
  const small = known.get(key)
  if (!soft.has(key) || !small || enough(small)) return
  await idle()
  const logo = await original(source, true)
  if (!logo) return
  tell(key, logo)
  await keep(key, logo)
}

function once(id: string, make: () => Promise<void>) {
  let task = asked.get(id)
  if (!task) asked.set(id, (task = make()))
  return task
}

// A logo that may be asked for next: its small copy, a few kilobytes, so that it is there at the press.
export function loadLogoAhead(source: LogoSource): Promise<void> {
  const key = keyOf(source)
  return once(key, () => findFirst(key, source))
}

// The logo of the game on the page: the small copy at once, then the original for a screen that is sharper
// than that. The promise ends when nothing better will come.
export function loadLogo(source: LogoSource): Promise<void> {
  const key = keyOf(source)
  return once('sharp|' + key, () => loadLogoAhead(source).then(() => sharpen(key, source)))
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => void listeners.delete(listener)
}

// The logo as far as it is known: undefined until then, null when there is none.
export function useLogo(source: LogoSource): TrimmedLogo | null | undefined {
  return useSyncExternalStore(subscribe, () => (source.logoUrl || source.steamAppId ? known.get(keyOf(source)) : null))
}
