import { statsAsked } from '../rate/ladder'

// How much of the stream's numbers stands over the game.
//   compact      what comes: the picture, the frames, the codec
//   full         how well it comes too: the delay, the bitrate, the path
//   diagnostics  every number the browser knows
export type StatsLevel = 'off' | 'compact' | 'full' | 'diagnostics'

const LEVELS: readonly StatsLevel[] = ['off', 'compact', 'full', 'diagnostics']

export const nextStatsLevel = (level: StatsLevel): StatsLevel => LEVELS[(LEVELS.indexOf(level) + 1) % LEVELS.length]!

// ?stats=1 opens all of it from the start: an automated browser cannot press the key.
export const firstStatsLevel = (search: string): StatsLevel => (statsAsked(search) ? 'diagnostics' : 'off')
