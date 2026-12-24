import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import type { Entry } from './journal'
import { readJournal, removeEntry, writeEntries } from './store'

export function useJournal(shelf: string) {
  const client = useQueryClient()
  const queryKey = ['journal', shelf]
  const { data, isError } = useQuery({
    queryKey,
    queryFn: () => readJournal(shelf),
    // It is on this device: always fresh, with or without a network.
    staleTime: 0,
    networkMode: 'always',
    retry: false,
  })
  const [failed, setFailed] = useState(false)
  const entries = data ?? []

  // What the player does shows at once. If the browser would not keep it, the journal says so.
  const change = (next: Entry[], write: Promise<unknown>) => {
    void client.cancelQueries({ queryKey })
    client.setQueryData(queryKey, next)
    write.then(
      () => setFailed(false),
      () => setFailed(true),
    )
  }
  return {
    entries,
    ready: !!data || isError,
    failed: failed || isError,
    save: (...changed: Entry[]) => {
      const ids = new Set(changed.map((e) => e.id))
      change([...entries.filter((e) => !ids.has(e.id)), ...changed], writeEntries(shelf, changed))
    },
    remove: (id: string) =>
      change(
        entries.filter((e) => e.id !== id),
        removeEntry(shelf, id),
      ),
  }
}
