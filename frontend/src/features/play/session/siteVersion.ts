// A tab opened before a deploy runs the old site's code against the new services: it started a
// session it could not begin, a black screen with no word. Before a game starts, the
// page compares the script it was built with to the one the server's index.html names now.

const ENTRY = /<script\b[^>]*\btype="module"[^>]*\bsrc="([^"]+)"/

// entryOf is the module script an index.html names, or null.
export function entryOf(html: string): string | null {
  return ENTRY.exec(html)?.[1] ?? null
}

// siteIsStale tells whether the server now serves another build than this page's. Not knowing
// (no network, no script) is not stale: the game starts as before.
export async function siteIsStale(
  fetchIndex: () => Promise<string> = () => fetch('/', { cache: 'no-store' }).then((r) => (r.ok ? r.text() : '')),
  own: string | null = document.querySelector('script[type="module"][src]')?.getAttribute('src') ?? null,
): Promise<boolean> {
  if (!own) return false
  try {
    const served = entryOf(await fetchIndex())
    return served !== null && served !== own
  } catch {
    return false
  }
}
