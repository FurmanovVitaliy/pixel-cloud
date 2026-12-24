// A player's journal of one game. A session writes itself down with pictures of it; the player
// adds notes. "left" is the one line about where to go on from.
export interface Entry {
  id: string
  // Whose journal and of which game (shelfOf).
  shelf: string
  kind: 'session' | 'note' | 'left'
  at: number
  // A session's last picture was taken then.
  until?: number
  text?: string
  // The newest first.
  shots?: string[]
  // The player's hours in the game when the note was written.
  playedMs?: number
}

export const shelfOf = (username: string, gameId: string) => username + '|' + gameId

// A reload or a lost connection within this time goes on with the same session.
const SAME_SESSION_MS = 10 * 60_000
const SHOTS_OF_LAST = 4
const SESSIONS_KEPT = 60

// What a new picture changes in the journal: the last session keeps several to choose from, an
// earlier one only its last, and the oldest sessions go. Notes are never touched.
export function withShot(entries: Entry[], shelf: string, shot: string, now: number) {
  const sessions = entries.filter((e) => e.kind === 'session').sort((a, b) => b.at - a.at)
  const last = sessions[0]
  if (last && now - (last.until ?? last.at) < SAME_SESSION_MS)
    return { put: [{ ...last, until: now, shots: [shot, ...(last.shots ?? [])].slice(0, SHOTS_OF_LAST) }], remove: [] }
  const started: Entry = {
    id: 'session|' + shelf + '|' + now,
    shelf,
    kind: 'session',
    at: now,
    until: now,
    shots: [shot],
  }
  const kept = sessions.slice(0, SESSIONS_KEPT - 1)
  return {
    put: [
      started,
      ...kept.filter((s) => (s.shots?.length ?? 0) > 1).map((s) => ({ ...s, shots: s.shots!.slice(0, 1) })),
    ],
    remove: sessions.slice(SESSIONS_KEPT - 1).map((s) => s.id),
  }
}

const dayOf = (at: number) => new Date(at).toDateString()

// The days of the journal, the newest first, each with its entries.
export function byDay(entries: Entry[]) {
  const days = new Map<string, Entry[]>()
  for (const entry of entries.filter((e) => e.kind !== 'left').sort((a, b) => b.at - a.at)) {
    const day = days.get(dayOf(entry.at))
    if (day) day.push(entry)
    else days.set(dayOf(entry.at), [entry])
  }
  return [...days.values()]
}

export function matching(days: Entry[][], search: string, notesOnly: boolean) {
  const words = search.trim().toLowerCase()
  const found = words
    ? days.map((day) => day.filter((e) => e.text?.toLowerCase().includes(words))).filter((day) => day.length)
    : days
  return notesOnly ? found.filter((day) => day.some((e) => e.kind === 'note')) : found
}
