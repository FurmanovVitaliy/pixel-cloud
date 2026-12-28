import { ChevronRight, Columns2, GalleryHorizontalEnd, LayoutGrid, Palette, SlidersHorizontal } from 'lucide-react'
import { useRef } from 'react'
import { usePreference } from '@/shared/lib/interfacePrefs'
import { usePad } from '@/shared/pad/bindings'
import { Panel } from '@/shared/ui/Panel'
import './settings.css'

const views = { Reel: GalleryHorizontalEnd, Grid: LayoutGrid, Split: Columns2 }

// X of the gamepad goes through the views, round from the last to the first.
export function ViewPicker() {
  const [view, set] = usePreference('view')
  const box = useRef<HTMLDivElement>(null)
  const names = Object.keys(views)
  usePad(box, { x: () => set(names[(names.indexOf(view) + 1) % names.length]!) }, { hints: { x: 'View' } })
  return (
    <div ref={box} data-pad-skip role="group" aria-label="Library view" className="lib-views library-choice">
      {Object.entries(views).map(([label, Icon]) => (
        <button
          key={label}
          type="button"
          aria-pressed={view === label}
          title={label}
          aria-label={label}
          onClick={() => set(label)}
        >
          <Icon aria-hidden size={17} />
          <span className="max-xl:hidden">{label}</span>
        </button>
      ))}
    </div>
  )
}

function Options({ label, name, items }: { label: string; name: 'density' | 'grid' | 'light'; items: string[] }) {
  const [value, set] = usePreference(name)
  return (
    <fieldset>
      <legend>{label}</legend>
      <div className="library-choice">
        {items.map((item) => (
          <button key={item} type="button" aria-pressed={value === item} onClick={() => set(item)}>
            {item}
          </button>
        ))}
      </div>
    </fieldset>
  )
}

// How the library looks. Its view and its order are chosen in its own toolbar. row: opened from a row of
// the account and not from that toolbar.
export function LibrarySettings({ row = false }: { row?: boolean }) {
  const title = 'Customize library'
  return (
    <Panel
      title={title}
      className={row ? 'account-row' : 'lib-tool lib-icon'}
      trigger={
        row ? (
          <>
            <SlidersHorizontal size={19} aria-hidden className="text-muted" />
            <span className="flex-1">{title}</span>
            <ChevronRight aria-hidden size={16} className="shrink-0 text-faint" />
          </>
        ) : (
          <>
            <Palette size={19} strokeWidth={1.8} aria-hidden className="text-muted" />
            <span className="sr-only">{title}</span>
          </>
        )
      }
    >
      {(close) => (
        <div className="library-settings">
          <Options name="density" label="Grid density" items={['Compact', 'Balanced', 'Large']} />
          <Options name="light" label="Ambient light" items={['Off', 'Soft', 'Vivid']} />
          <Options name="grid" label="Background grid" items={['Reactive', 'Calm', 'Off']} />
          <button type="button" className="library-done tap-44" onClick={close}>
            Done
          </button>
        </div>
      )}
    </Panel>
  )
}
