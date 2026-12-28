import { Bookmark, Clock3, Image } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { formatPlaytime } from '@/entities/game'
import type { Entry } from '@/entities/journal'

type Note = { text: string; shots?: string[]; playedMs?: number; left: boolean }

// A new note, or one being changed. What can go with it is offered as switches: on a new note the last
// session's picture is already on, on an old one what it was saved with.
export function JournalComposer({
  note,
  shots,
  playedMs,
  onSave,
  onCancel,
}: {
  note?: Entry
  shots: string[]
  playedMs: number
  onSave: (note: Note) => void
  onCancel: () => void
}) {
  const [text, setText] = useState(note?.text ?? '')
  const [picked, setPicked] = useState(0)
  const [withShot, setWithShot] = useState(note ? !!note.shots?.length : shots.length > 0)
  const [withTime, setWithTime] = useState(!!note?.playedMs)
  const [left, setLeft] = useState(false)
  const field = useRef<HTMLTextAreaElement>(null)
  useEffect(() => {
    const words = field.current!
    words.focus({ preventScroll: true })
    words.setSelectionRange(words.value.length, words.value.length)
  }, [])

  const extras = [
    { name: 'Screenshot', Icon: Image, on: withShot, set: setWithShot, off: !shots.length },
    {
      name: playedMs ? formatPlaytime(playedMs) + ' played' : 'Playtime',
      Icon: Clock3,
      on: withTime,
      set: setWithTime,
      off: !playedMs,
    },
    { name: 'Where I left off', Icon: Bookmark, on: left, set: setLeft, off: false },
  ]
  return (
    <form
      className="journal-composer"
      data-ring-edge
      onSubmit={(e) => {
        e.preventDefault()
        const words = text.trim()
        if (!words) return
        onSave({
          text: words,
          left,
          ...(withShot && { shots: [shots[picked]!] }),
          ...(withTime && { playedMs }),
        })
      }}
      onKeyDown={(e) => {
        if (e.key === 'Escape') {
          e.stopPropagation()
          onCancel()
        }
        if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) e.currentTarget.requestSubmit()
      }}
    >
      <textarea
        ref={field}
        rows={3}
        maxLength={2000}
        aria-label="Note"
        placeholder="What happened, what to do next"
        value={text}
        onChange={(e) => setText(e.target.value)}
      />
      {withShot && (
        <div className="journal-picks" role="group" aria-label="Screenshots of the last session">
          {shots.map((shot, i) => (
            <button
              key={i}
              type="button"
              aria-label={'Screenshot ' + (i + 1)}
              aria-pressed={picked === i}
              onClick={() => setPicked(i)}
            >
              <img src={shot} alt="" />
            </button>
          ))}
        </div>
      )}
      <div className="journal-extras" role="group" aria-label="Add to the note">
        {extras.map(({ name, Icon, on, set, off }) => (
          <button key={name} type="button" aria-pressed={on} disabled={off} title={name} onClick={() => set(!on)}>
            <Icon aria-hidden /> <span>{name}</span>
          </button>
        ))}
      </div>
      <div className="journal-done">
        <button type="button" onClick={onCancel}>
          Cancel
        </button>
        <button type="submit" disabled={!text.trim()}>
          Save note
        </button>
      </div>
    </form>
  )
}
