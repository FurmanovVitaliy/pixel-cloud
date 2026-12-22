import { useLayoutEffect, useRef, useState } from 'react'
import { Button } from '@/shared/ui'

// Keep the confirmation inside the sessions panel. The safe answer always has focus and
// the second click of a double click cannot end all sessions.
export function SessionsBar({
  more,
  expanded,
  onMore,
  everywhere,
  busy,
  onEverywhere,
}: {
  more: number
  expanded: boolean
  onMore: () => void
  everywhere: boolean
  busy: boolean
  onEverywhere: () => void
}) {
  const [asked, setAsked] = useState<number>()
  const cancel = useRef<HTMLButtonElement>(null)
  const main = useRef<HTMLButtonElement>(null)
  useLayoutEffect(() => {
    if (asked !== undefined) cancel.current?.focus()
  }, [asked])
  if (!more && !everywhere) return null
  return (
    <div className="mt-4 flex flex-wrap items-center justify-between gap-2">
      {asked !== undefined ? (
        <>
          <p className="w-full text-[14px]" role="alert">
            End every session, including this one?
          </p>
          <Button
            ref={cancel}
            variant="outline"
            disabled={busy}
            onClick={() => {
              setAsked(undefined)
              main.current?.focus()
            }}
          >
            Cancel
          </Button>
        </>
      ) : (
        more > 0 && (
          <Button variant="quiet" aria-expanded={expanded} onClick={onMore}>
            {expanded ? 'Show fewer' : `Show ${more} more`}
          </Button>
        )
      )}
      {everywhere && (
        <Button
          ref={main}
          variant="quiet"
          className="ml-auto text-danger!"
          disabled={busy}
          onClick={() => {
            if (asked === undefined) setAsked(performance.now())
            else if (performance.now() - asked > 400) onEverywhere()
          }}
        >
          Log out everywhere
        </Button>
      )}
    </div>
  )
}
