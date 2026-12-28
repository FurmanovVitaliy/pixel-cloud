// Fetched game data counts as fresh this long: the page's own request does not repeat it.
export const FRESH_MS = 30_000
// A page takes the data asked for ahead of it (prefetchFirst) as it is for this long, rather than
// asking again the moment it mounts.
export const AHEAD_MS = 5_000
