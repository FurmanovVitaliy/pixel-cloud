import { LayoutGrid, Check, Grid2x2, SlidersHorizontal, Vibrate, Volume2 } from 'lucide-react'
import { useState } from 'react'
import { SORTS, storedSort, storeSort } from '@/entities/game'
import { usePreference } from '@/shared/lib/interfacePrefs'
import { AccountLink, AccountRow } from './AccountPanel'

function Options<T extends string>({
  choices,
  value,
  select,
}: {
  choices: { key: T; label: string }[]
  value: string
  select: (option: T) => void
}) {
  return (
    <div className="mt-4 grid gap-2">
      {choices.map(({ key, label }) => (
        <button
          key={key}
          type="button"
          aria-pressed={key === value}
          onClick={() => select(key)}
          className="account-row"
        >
          {label}
          {key === value && <Check size={18} aria-hidden className="ml-auto text-focus" />}
        </button>
      ))}
    </div>
  )
}

function Feedback({ sound = false }: { sound?: boolean }) {
  const [value, set] = usePreference(sound ? 'sounds' : 'haptics')
  const Icon = sound ? Volume2 : Vibrate
  const on = value !== 'Off'
  return (
    <button
      type="button"
      className="account-row"
      role="switch"
      aria-checked={on}
      onClick={() => set(on ? 'Off' : 'On')}
      title="Applies to gamepad navigation"
    >
      <Icon aria-hidden size={19} strokeWidth={1.7} className="text-muted" />
      <span className="flex-1">{sound ? 'Gamepad sounds' : 'Gamepad haptics'}</span>
      <i aria-hidden />
    </button>
  )
}

export function Preferences({ count }: { count?: number }) {
  const [grid, setGrid] = usePreference('grid')
  const [sort, setSort] = useState(() => storedSort() ?? 'name')
  return (
    <>
      <section>
        <h2>Preferences</h2>
        <div className="account-list">
          <Feedback sound />
          <Feedback />
          <AccountRow icon={Grid2x2} label="Background grid" value={grid}>
            <p>Reactive follows your mouse. Touchscreens and reduced motion keep the grid still.</p>
            <Options
              value={grid}
              select={setGrid}
              choices={['Reactive', 'Calm', 'Off'].map((key) => ({ key, label: key }))}
            />
          </AccountRow>
        </div>
      </section>
      <section>
        <h2>Library</h2>
        <div className="account-list">
          <AccountRow icon={SlidersHorizontal} label="Customize library">
            <p>Choose the default game order on this device.</p>
            <Options
              value={sort}
              choices={SORTS}
              select={(key) => {
                storeSort(key)
                setSort(key)
              }}
            />
          </AccountRow>
          <AccountLink
            icon={LayoutGrid}
            label="Open library"
            to="/library"
            value={count == null ? undefined : count === 1 ? '1 game' : count + ' games'}
          />
        </div>
      </section>
    </>
  )
}
