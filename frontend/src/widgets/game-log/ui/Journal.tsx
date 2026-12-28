import { Bookmark, Clock3, Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { formatPlaytime } from '@/entities/game'
import { byDay, matching, shelfOf, useJournal, type Entry } from '@/entities/journal'
import { Panel } from '@/shared/ui/Panel'
import { JournalComposer } from './JournalComposer'
import { Swap } from '@/shared/ui/Swap'
import './journal.css'
import './journalComposer.css'

function dayName(at: number) {
  const day = new Date(at)
  const today = new Date()
  if (day.toDateString() === today.toDateString()) return 'Today'
  today.setDate(today.getDate() - 1)
  return day.toDateString() === today.toDateString() ? 'Yesterday' : day.toLocaleDateString()
}

// With no more entries than this all of them are seen at once: there is nothing to search or filter.
const FEW = 3

const timeOf = (at: number) => new Date(at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })

function JournalEntry({ entry, onEdit, onRemove }: { entry: Entry; onEdit: () => void; onRemove: () => void }) {
  const [asked, setAsked] = useState(false)
  const what = entry.kind === 'note' ? 'note' : 'session'
  const shot = entry.shots?.[0]
  return (
    <li className="journal-entry" data-kind={entry.kind}>
      {shot && (
        <Panel
          title={dayName(entry.at) + ', ' + timeOf(entry.at)}
          label="Open the screenshot"
          className="journal-shot"
          trigger={<img src={shot} alt="" />}
        >
          <img src={shot} alt="Screenshot of the session" className="w-full rounded-xl" />
        </Panel>
      )}
      <div>
        <p>{entry.text ?? 'Played'}</p>
        <small className="tabular">
          {timeOf(entry.at)}
          {!!entry.playedMs && (
            <>
              <Clock3 aria-hidden /> {formatPlaytime(entry.playedMs)}
            </>
          )}
        </small>
      </div>
      {entry.kind === 'note' && !asked && (
        <button type="button" className="journal-act" data-edit={entry.id} aria-label="Edit this note" onClick={onEdit}>
          <Pencil aria-hidden />
        </button>
      )}
      <button
        type="button"
        className="journal-act journal-remove"
        aria-label={(asked ? 'Confirm deleting this ' : 'Delete this ') + what}
        data-asked={asked || undefined}
        onClick={() => (asked ? onRemove() : setAsked(true))}
        onBlur={() => setAsked(false)}
      >
        {asked ? 'Delete' : <Trash2 aria-hidden />}
      </button>
    </li>
  )
}

// Stays while the game changes: the frames and the buttons stand still, and what was written about
// one game gives its place to what was written about the next.
export function Journal({ gameId, username, playedMs }: { gameId: string; username: string; playedMs: number }) {
  const shelf = shelfOf(username, gameId)
  const { entries, ready, failed, save, remove } = useJournal(shelf)
  const [search, setSearch] = useState('')
  const [notesOnly, setNotesOnly] = useState(false)
  // The note being changed, or a new one.
  const [writing, setWriting] = useState<Entry | 'new'>()
  const [shown, setShown] = useState(shelf)
  if (shown !== shelf) {
    setShown(shelf)
    setSearch('')
    setNotesOnly(false)
    setWriting(undefined)
  }
  const root = useRef<HTMLDivElement>(null)
  // On a phone the journal is in a window, and the window scrolls.
  const scroller = () => root.current?.closest('.account-body') ?? root.current
  const before = useRef<{ top: number; opener: string }>(undefined)
  const write = (what: Entry | 'new') => {
    const opener = what === 'new' ? '.journal-add' : `[data-edit="${CSS.escape(what.id)}"]`
    before.current = { top: scroller()?.scrollTop ?? 0, opener }
    setWriting(what)
  }
  // The list comes back where it was left.
  useLayoutEffect(() => {
    if (writing || !before.current) return
    const { top, opener } = before.current
    before.current = undefined
    void scroller()?.scrollTo(0, top)
    root.current?.querySelector<HTMLElement>(opener)?.focus({ preventScroll: true })
  }, [writing])
  useEffect(() => void scroller()?.scrollTo(0, 0), [shelf])

  const leftId = 'left|' + shelf
  const leftOff = (text: string): Entry => ({ id: leftId, shelf, kind: 'left', at: Date.now(), text })
  const days = byDay(entries)
  const found = matching(days, search, notesOnly)
  const kept = days.flat()
  const lastSession = kept.find((e) => e.kind === 'session')
  const read = ready ? shelf : undefined
  // What leads the row of tools: the search, or a word on what is here. Until the next journal is
  // read the last one's stays, so a search that both of them have does not blink.
  const leads = kept.length > FEW || !!search || notesOnly ? 'search' : kept.length > 0 ? 'some' : 'none'
  const [lead, setLead] = useState<typeof leads>()
  if (ready && lead !== leads) setLead(leads)

  if (writing) {
    const note = writing === 'new' ? undefined : writing
    const offered = [...new Set([...(note?.shots ?? []), ...(lastSession?.shots ?? [])])].slice(0, 4)
    return (
      <div ref={root} className="journal" data-writing>
        <JournalComposer
          note={note}
          shots={offered}
          playedMs={note?.playedMs ?? playedMs}
          onCancel={() => setWriting(undefined)}
          onSave={({ left, ...written }) => {
            const now = Date.now()
            const { id, at } = note ?? { id: 'note|' + shelf + '|' + now, at: now }
            save({ id, shelf, kind: 'note', at, ...written }, ...(left ? [leftOff(written.text)] : []))
            // A new note is the first in the list.
            if (!note && before.current) before.current.top = 0
            setWriting(undefined)
          }}
        />
      </div>
    )
  }
  return (
    <div ref={root} className="journal">
      <label className="journal-left" data-ring-edge>
        <span>
          <Bookmark fill="currentColor" aria-hidden /> Where I left off
        </span>
        <div className="swaps">
          <Swap id={read}>
            <textarea
              rows={2}
              maxLength={300}
              placeholder="Write where you stopped, to pick it up next time"
              value={entries.find((e) => e.id === leftId)?.text ?? ''}
              onChange={(e) => save(leftOff(e.target.value))}
            />
          </Swap>
        </div>
      </label>

      <div className="journal-tools">
        <div className="journal-lead swaps">
          <Swap id={lead}>
            {lead === 'search' ? (
              <label className="journal-search" data-ring-edge>
                <Search aria-hidden />
                <input
                  type="search"
                  aria-label="Search the journal"
                  placeholder="Search"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                />
              </label>
            ) : (
              <p className="journal-empty">
                {lead === 'some' ? 'Sessions and notes' : 'No notes yet. Play a session or write the first one.'}
              </p>
            )}
          </Swap>
        </div>
        {lead === 'search' && (
          <button
            type="button"
            role="switch"
            aria-checked={notesOnly}
            className="journal-switch"
            onClick={() => setNotesOnly((on) => !on)}
          >
            <i aria-hidden /> Only days with notes
          </button>
        )}
        <button type="button" className="journal-add" onClick={() => write('new')}>
          <Plus aria-hidden /> Note
        </button>
      </div>

      {failed && (
        <p role="alert" className="journal-empty">
          This browser does not keep the journal. A private window or full storage may be the reason.
        </p>
      )}
      <div className="swaps">
        <Swap id={read}>
          {kept.length > 0 && found.length === 0 && <p className="journal-empty">Nothing found.</p>}
          <div className="journal-days">
            {found.map((day) => (
              <section key={day[0]!.id}>
                <h3>{dayName(day[0]!.at)}</h3>
                <ul>
                  {day.map((entry) => (
                    <JournalEntry
                      key={entry.id}
                      entry={entry}
                      onEdit={() => write(entry)}
                      onRemove={() => remove(entry.id)}
                    />
                  ))}
                </ul>
              </section>
            ))}
          </div>
        </Swap>
      </div>
    </div>
  )
}
