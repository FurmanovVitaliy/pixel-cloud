import type { OlderCopy } from '@/entities/keys'

// OlderCopyQuestion asks the player whether to play with a copy of their saved games older than
// the one this browser last saw.
export interface OlderCopyQuestion {
  copy: OlderCopy
  answer: (play: boolean) => void
}

// UntrustedQuestion asks the player whether to play their Steam on a home PC the owner has not
// marked trusted: the sign-in is not kept there, Steam asks for it and signs out at the end.
export interface UntrustedQuestion {
  answer: (play: boolean) => void
}

// BusyQuestion asks a player still in a session of another game whether to end it and start this
// one: a player has one session at a time, and a left one waits 5 minutes for them.
export interface BusyQuestion {
  current: { gameId: string; name: string }
  answer: (end: boolean) => void
}

export class BusyKept extends Error {
  constructor(name: string) {
    super(name ? `You are still playing ${name}.` : 'You are still in another game.')
    this.name = 'BusyKept'
  }
}

export class UntrustedRefused extends Error {
  constructor() {
    super('You chose not to sign in to Steam on this server.')
    this.name = 'UntrustedRefused'
  }
}

// ask shows a question until the player answers it.
export function ask<Q extends { answer: (play: boolean) => void }>(
  show: (q: Q | null) => void,
  question: Omit<Q, 'answer'>,
): Promise<boolean> {
  return new Promise((resolve) =>
    show({
      ...question,
      answer: (play: boolean) => {
        show(null)
        resolve(play)
      },
    } as Q),
  )
}
