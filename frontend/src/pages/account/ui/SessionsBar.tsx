import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Button } from '@/shared/ui'

// The sessions' bar: "Show more" on the left, "Log out everywhere" on the right, one row at every
// width. Logging out everywhere is asked once more, in place: "Show more" leaves to the left, the
// question comes in where it was, and Cancel opens beside the same red button, which now answers.
// The question shows only where it fits whole on the row without moving the buttons; a sentence
// cut short or buttons pushed aside read worse than no sentence.
const QUESTION = 'End every session, this one too?'
// A second press too soon after the first is the same double-click, not an answer.
const ANSWER_AFTER_MS = 400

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
  const [asking, setAsking] = useState(false)
  const [askedAt, setAskedAt] = useState(0)
  const [fits, setFits] = useState(false)
  const row = useRef<HTMLDivElement>(null)
  const main = useRef<HTMLButtonElement>(null)
  const cancel = useRef<HTMLButtonElement>(null)
  const question = useRef<HTMLParagraphElement>(null)

  // The room the question would have beside both buttons once Cancel is open.
  useLayoutEffect(() => {
    const measure = () => {
      if (!row.current || !main.current || !cancel.current || !question.current) return
      const room = row.current.clientWidth - main.current.offsetWidth - (cancel.current.offsetWidth + 8) - 16
      setFits(question.current.scrollWidth <= room)
    }
    measure()
    const resized = new ResizeObserver(measure)
    if (row.current) resized.observe(row.current)
    document.fonts?.ready.then(measure)
    return () => resized.disconnect()
  }, [everywhere])

  // The pressed button's partner takes the focus: Cancel, the safe answer, on the question;
  // the red button again after Cancel, which closes under the focus.
  const opened = useRef(false)
  useEffect(() => {
    if (asking) cancel.current?.focus({ preventScroll: true })
    else if (opened.current) {
      const active = document.activeElement
      if (!active || active === document.body || active === cancel.current) main.current?.focus({ preventScroll: true })
    }
    opened.current = asking
  }, [asking])

  if (!more && !everywhere) return null
  const fade = 'transition-[opacity,translate] duration-(--dur-4) ease-out-expo motion-reduce:transition-none'
  return (
    <div ref={row} className="mt-5 flex items-center gap-4">
      {/* "Show more" and the question share one place on the left. */}
      <div className="grid min-w-0 flex-1 items-center [&>*]:col-start-1 [&>*]:row-start-1">
        {more > 0 && (
          <Button
            variant="quiet"
            aria-expanded={expanded}
            inert={asking}
            className={`shrink-0 justify-self-start whitespace-nowrap max-sm:px-3.5 ${fade} ${asking ? 'pointer-events-none -translate-x-3 opacity-0' : ''}`}
            onClick={onMore}
          >
            {/* A phone keeps it short, so it never takes two lines beside the red button. */}
            {expanded ? (
              'Show fewer'
            ) : (
              <>
                <span className="max-sm:hidden">Show </span>
                {more} more
              </>
            )}
          </Button>
        )}
        {everywhere && (
          <p
            ref={question}
            aria-hidden={!(asking && fits)}
            className={`max-w-full justify-self-start overflow-hidden text-[14px] whitespace-nowrap text-ink ${fade} ${
              asking && fits ? 'opacity-100 delay-75' : 'pointer-events-none translate-x-3 opacity-0'
            }`}
          >
            {QUESTION}
          </p>
        )}
      </div>
      {everywhere && (
        <div className="flex shrink-0 items-center">
          <Button
            ref={main}
            variant="quiet"
            className="text-danger! max-sm:px-3.5"
            disabled={busy}
            aria-label={asking ? `${QUESTION} Log out everywhere` : undefined}
            onClick={() => {
              if (!asking) {
                setAsking(true)
                setAskedAt(performance.now())
              } else if (performance.now() - askedAt > ANSWER_AFTER_MS) onEverywhere()
            }}
          >
            Log out everywhere
          </Button>
          {/* Cancel opens beside it; closed, it takes no room and no focus. */}
          <div
            inert={!asking}
            className={`grid transition-[grid-template-columns,opacity] duration-(--dur-4) ease-out-expo motion-reduce:transition-none ${
              asking ? 'grid-cols-[1fr] opacity-100' : 'grid-cols-[0fr] opacity-0'
            }`}
          >
            <div className="min-w-0 overflow-hidden">
              <div className="w-max pl-2">
                <Button ref={cancel} variant="quiet" className="max-sm:px-3.5" onClick={() => setAsking(false)}>
                  Cancel
                </Button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
